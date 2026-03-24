package simulator

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/brocaar/chirpstack-simulator/internal/basicstation/structs"
	"github.com/brocaar/lorawan"
	"github.com/chirpstack/chirpstack/api/go/v4/gw"
	"github.com/gorilla/websocket"
	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

type BasicStationClient struct {
	sync.RWMutex
	conn      *websocket.Conn
	gatewayID lorawan.EUI64
	server    string
	tlsConfig *tls.Config

	downlinkHandler func(dn structs.DownlinkFrame)
}

func WithBasicStation(server, caCert, tlsCert, tlsKey string) GatewayOption {
	return func(g *Gateway) error {
		if server == "" {
			return nil
		}
		var tlsConfig *tls.Config
		if caCert != "" || (tlsCert != "" && tlsKey != "") {
			tlsConfig = &tls.Config{}
			if caCert != "" {
				b, err := ioutil.ReadFile(caCert)
				if err != nil {
					return errors.Wrap(err, "read ca certificate error")
				}
				certpool := x509.NewCertPool()
				certpool.AppendCertsFromPEM(b)
				tlsConfig.RootCAs = certpool
			}
			if tlsCert != "" && tlsKey != "" {
				kp, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
				if err != nil {
					return errors.Wrap(err, "read tls key-pair error")
				}
				tlsConfig.Certificates = []tls.Certificate{kp}
			}
		}

		client := &BasicStationClient{
			gatewayID: g.gatewayID,
			server:    server,
			tlsConfig: tlsConfig,
		}

		g.bsClient = client
		return nil
	}
}

func (c *BasicStationClient) connectLoop() {
	for {
		err := c.connect()
		if err != nil {
			log.WithError(err).WithFields(log.Fields{
				"gateway_id": c.gatewayID.String(),
				"server":     c.server,
			}).Error("simulator: basicstation connect error")
			time.Sleep(2 * time.Second)
			continue
		}

		log.Info("simulator: basicstation connected")
		c.sendVersion()
		c.readLoop()
		log.Info("simulator: basicstation disconnected")
		time.Sleep(2 * time.Second)
	}
}

func (c *BasicStationClient) connect() error {
	dialer := websocket.Dialer{
		TLSClientConfig: c.tlsConfig,
	}

	header := http.Header{}
	if c.tlsConfig != nil && c.tlsConfig.ServerName != "" {
		header.Add("Authorization", "Bearer "+c.tlsConfig.ServerName) // Note: user config apiKey can be set in basic station if required
	}
	header.Add("router", c.gatewayID.String())

	url := c.server
	if !strings.HasSuffix(url, c.gatewayID.String()) {
		if strings.HasSuffix(url, "/") {
			url = url + c.gatewayID.String()
		} else {
			url = url + "/" + c.gatewayID.String()
		}
	}
	log.WithFields(log.Fields{
		"gateway_id":    c.gatewayID.String(),
		"url":           url,
		"tls_client":    dialer.TLSClientConfig != nil,
		"header_router": header.Get("router"),
	}).Debug("simulator: basicstation dialling websocket")

	conn, resp, err := dialer.Dial(url, header)
	if err != nil {
		if resp != nil {
			log.WithFields(log.Fields{
				"status": resp.StatusCode,
				"url":    url,
			}).Error("simulator: basicstation HTTP response error")

			// Try to log body for more details
			b, _ := ioutil.ReadAll(resp.Body)
			if len(b) > 0 {
				log.Errorf("simulator: basicstation error body: %s", string(b))
			}
		}
		return err
	}

	c.Lock()
	c.conn = conn
	c.Unlock()

	return nil
}

func (c *BasicStationClient) sendVersion() {
	v := map[string]interface{}{
		"msgtype":  "version",
		"station":  "chirpstack-simulator",
		"firmware": "1.0",
		"package":  "1.0",
		"model":    "simulator",
		"protocol": 2,
		"features": "",
	}

	log.WithFields(log.Fields{
		"gateway_id": c.gatewayID.String(),
		"msgtype":    "version",
	}).Debug("simulator: sending basicstation version message")

	c.writeJSON(v)
}

func (c *BasicStationClient) readLoop() {
	for {
		c.RLock()
		conn := c.conn
		c.RUnlock()

		if conn == nil {
			return
		}

		_, b, err := conn.ReadMessage()
		if err != nil {
			log.WithError(err).Error("simulator: basicstation read error (connection closed)")
			c.Lock()
			c.conn.Close()
			c.conn = nil
			c.Unlock()
			return
		}

		log.WithFields(log.Fields{
			"gateway_id": c.gatewayID.String(),
			"payload":    string(b),
		}).Debug("simulator: basicstation message received")

		var msgType struct {
			MessageType structs.MessageType `json:"msgtype"`
		}
		if err := json.Unmarshal(b, &msgType); err != nil {
			log.WithError(err).Error("simulator: basicstation unmarshal msgtype error")
			continue
		}

		switch msgType.MessageType {
		case structs.DownlinkMessage:
			var dn structs.DownlinkFrame
			if err := json.Unmarshal(b, &dn); err != nil {
				log.WithError(err).Error("simulator: basicstation unmarshal dnmsg error")
				continue
			}
			if c.downlinkHandler != nil {
				c.downlinkHandler(dn)
			}
		}
	}
}

func (c *BasicStationClient) writeJSON(v interface{}) error {
	c.RLock()
	defer c.RUnlock()
	if c.conn == nil {
		return errors.New("not connected")
	}
	return c.conn.WriteJSON(v)
}

func (c *BasicStationClient) SendUplinkFrame(pl gw.UplinkFrame) error {
	raw := pl.PhyPayload
	if len(raw) < 5 {
		return errors.New("simulator: phypayload too short")
	}

	dr := 0
	if lora := pl.TxInfo.GetModulation().GetLora(); lora != nil {
		dr = 0 // mapping this to DR is not strictly required for tests
	}

	rmd := structs.RadioMetaData{
		DR:   dr,
		Freq: pl.TxInfo.Frequency,
		UpInfo: structs.UpInfo{
			RxTime: float64(time.Now().UnixNano()) / float64(time.Second),
			RSSI:   -50,
			SNR:    5.5,
		},
	}

	mhdr := raw[0]
	mtype := mhdr >> 5

	if mtype == 0 { // JoinRequest
		if len(raw) < 23 {
			return errors.New("simulator: phypayload too short for jreq")
		}

		joinEuiBytes := raw[1:9]
		devEuiBytes := raw[9:17]
		// Convert little-endian bytes to EUI64 (big-endian representation)
		var joinEui, devEui [8]byte
		for i := 0; i < 8; i++ {
			joinEui[i] = joinEuiBytes[7-i]
			devEui[i] = devEuiBytes[7-i]
		}
		// Format as "xxxx:xxxx:xxxx:xxxx"
		joinEuiStr := fmt.Sprintf("%02x%02x:%02x%02x:%02x%02x:%02x%02x",
			joinEui[0], joinEui[1], joinEui[2], joinEui[3],
			joinEui[4], joinEui[5], joinEui[6], joinEui[7])
		devEuiStr := fmt.Sprintf("%02x%02x:%02x%02x:%02x%02x:%02x%02x",
			devEui[0], devEui[1], devEui[2], devEui[3],
			devEui[4], devEui[5], devEui[6], devEui[7])

		devNonce := binary.LittleEndian.Uint16(raw[17:19])
		mic := int32(binary.LittleEndian.Uint32(raw[len(raw)-4:]))

		jreq := structs.JoinRequest{
			RadioMetaData: rmd,
			MessageType:   structs.JoinRequestMessage,
			MHdr:          mhdr,
			JoinEUI:       joinEuiStr,
			DevEUI:        devEuiStr,
			DevNonce:      devNonce,
			MIC:           mic,
		}
		// Log the JSON for debugging
		if b, err := json.Marshal(jreq); err == nil {
			log.WithFields(log.Fields{
				"gateway_id": c.gatewayID.String(),
				"json":       string(b),
			}).Debug("simulator: sending join request JSON")
		}
		return c.writeJSON(jreq)

	} else { // Data
		if len(raw) < 13 {
			return errors.New("simulator: phypayload too short for data")
		}

		devAddr := int32(binary.LittleEndian.Uint32(raw[1:5]))
		fCtrl := raw[5]
		fCnt := binary.LittleEndian.Uint16(raw[6:8])
		fOptsLen := fCtrl & 0x0F

		fopts := ""
		if fOptsLen > 0 && len(raw) >= int(8+fOptsLen+4) {
			fopts = hex.EncodeToString(raw[8 : 8+fOptsLen])
		}

		fport := -1
		frmPayload := ""
		payloadLen := len(raw) - 4 - int(8+fOptsLen)
		if payloadLen > 0 {
			fport = int(raw[8+fOptsLen])
			if payloadLen > 1 {
				frmPayload = hex.EncodeToString(raw[9+fOptsLen : len(raw)-4])
			}
		}

		mic := int32(binary.LittleEndian.Uint32(raw[len(raw)-4:]))

		updf := structs.UplinkDataFrame{
			RadioMetaData: rmd,
			MessageType:   structs.UplinkDataFrameMessage,
			MHDR:          mhdr,
			DevAddr:       devAddr,
			FCtrl:         fCtrl,
			FCnt:          fCnt,
			FOpts:         fopts,
			FPort:         fport,
			FRMPayload:    frmPayload,
			MIC:           mic,
		}
		return c.writeJSON(updf)
	}
}

func (c *BasicStationClient) SendDownlinkTxAck(pl gw.DownlinkTxAck) error {
	// Send basicstation dntxed
	dntxed := map[string]interface{}{
		"msgtype": "dntxed",
		"diid":    pl.DownlinkId,
	}
	return c.writeJSON(dntxed)
}

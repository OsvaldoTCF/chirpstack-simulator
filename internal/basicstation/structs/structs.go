package structs

type MessageType string

const (
	JoinRequestMessage     MessageType = "jreq"
	UplinkDataFrameMessage MessageType = "updf"
	DownlinkMessage        MessageType = "dnmsg"
)

type UpInfo struct {
	RxTime float64 `json:"rxtime"`
	RCtx   uint64  `json:"rctx"`
	XTime  uint64  `json:"xtime"`
	RSSI   float32 `json:"rssi"`
	SNR    float32 `json:"snr"`
}

type RadioMetaData struct {
	DR     int    `json:"DR"`
	Freq   uint32 `json:"Freq"`
	UpInfo UpInfo `json:"upinfo"`
}

type UplinkDataFrame struct {
	RadioMetaData
	MessageType MessageType `json:"msgtype"`
	MHDR        uint8       `json:"Mhdr"`
	DevAddr     int32       `json:"DevAddr"`
	FCtrl       uint8       `json:"FCtrl"`
	FCnt        uint16      `json:"FCnt"`
	FOpts       string      `json:"FOpts"`
	FPort       int         `json:"FPort"`
	FRMPayload  string      `json:"FRMPayload"`
	MIC         int32       `json:"MIC"`
}

type JoinRequest struct {
	RadioMetaData
	MessageType MessageType `json:"msgtype"`
	MHdr        uint8       `json:"MHdr"`
	JoinEUI     string      `json:"JoinEui"`
	DevEUI      string      `json:"DevEui"`
	DevNonce    uint16      `json:"DevNonce"`
	MIC         int32       `json:"MIC"`
}

type DownlinkFrame struct {
	MessageType MessageType `json:"msgtype"`
	DevEui      string      `json:"DevEui"`
	DC          int         `json:"dC"`
	DIID        uint32      `json:"diid"`
	PDU         string      `json:"pdu"`
	Priority    int         `json:"priority"`
	RxDelay     *int        `json:"RxDelay,omitempty"`
	RX1DR       *int        `json:"RX1DR,omitempty"`
	RX1Freq     *uint32     `json:"RX1Freq,omitempty"`
	RX2DR       *int        `json:"RX2DR,omitempty"`
	RX2Freq     *uint32     `json:"RX2Freq,omitempty"`
	DR          *int        `json:"DR,omitempty"`
	Freq        *uint32     `json:"Freq,omitempty"`
	GPSTime     *uint64     `json:"gpstime,omitempty"`
	XTime       *uint64     `json:"xtime,omitempty"`
	RCtx        *uint64     `json:"rctx,omitempty"`
	MuxTime     *float64    `json:"MuxTime,omitempty"`
}

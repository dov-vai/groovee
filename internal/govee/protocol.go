package govee

// The Govee LAN API speaks small JSON messages, each wrapped in a "msg" object
// with a "cmd" and a "data" payload. These types model the wire format.

// command is the envelope every outgoing message shares.
type command struct {
	Msg message `json:"msg"`
}

type message struct {
	Cmd  string      `json:"cmd"`
	Data interface{} `json:"data"`
}

func newCommand(cmd string, data interface{}) command {
	return command{Msg: message{Cmd: cmd, Data: data}}
}

// scanData is the payload of a discovery probe.
type scanData struct {
	AccountTopic string `json:"account_topic"`
}

// scanReply is what a device sends back in response to a scan probe.
type scanReply struct {
	Msg struct {
		Cmd  string `json:"cmd"`
		Data struct {
			IP         string `json:"ip"`
			Device     string `json:"device"` // MAC address
			SKU        string `json:"sku"`    // model
			DevicePort int    `json:"devicePort"`
		} `json:"data"`
	} `json:"msg"`
}

// statusReply models the response to a status query.
type statusReply struct {
	Msg struct {
		Cmd  string `json:"cmd"`
		Data struct {
			OnOff      int `json:"onOff"`
			Brightness int `json:"brightness"`
			Color      struct {
				R int `json:"r"`
				G int `json:"g"`
				B int `json:"b"`
			} `json:"color"`
			ColorTemInKelvin int `json:"colorTemInKelvin"`
			// Pt is a base64 razer packet some firmware attaches to its "status"
			// reply; see parseStreamState.
			Pt string `json:"pt"`
		} `json:"data"`
	} `json:"msg"`
}

func scanCommand() command {
	return newCommand("scan", scanData{AccountTopic: "reserve"})
}

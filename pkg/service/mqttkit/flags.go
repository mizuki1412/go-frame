package mqttkit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	MQTTBroker             = "mqtt.broker"
	MQTTClientID           = "mqtt.clientId"
	MQTTUsername           = "mqtt.username"
	MQTTPwd                = "mqtt.pwd"
	MQTTInsecureSkipVerify = "mqtt.insecureSkipVerify"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(MQTTBroker, "", "eg: tcp://xx.xx.xx")
		f.String(MQTTClientID, "client", "")
		f.String(MQTTUsername, "", "")
		f.String(MQTTPwd, "", "")
		f.Bool(MQTTInsecureSkipVerify, false, "mqtt ssl 连接跳过 TLS 证书校验（自签证书场景显式开启）")
	})
}

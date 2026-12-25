package mqttkit

import (
	"sync"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/library/cryptokit"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
)

var client *Client

var _once sync.Once

func New() *Client {
	_once.Do(func() {
		if configkit.GetString(MQTTBroker) == "" {
			panic(exception.New("请填写broker"))
		}
		client = NewClient(ConnectParam{
			Broker:   configkit.GetString(MQTTBroker),
			Id:       configkit.GetString(MQTTClientID, cryptokit.ID()),
			Username: configkit.GetString(MQTTUsername),
			Pwd:      configkit.GetString(MQTTPwd),
			// ssl:// 连接时是否跳过证书校验，默认 false（校验证书，见 P2-2）
			InsecureSkipVerify: configkit.GetBool(MQTTInsecureSkipVerify),
		})
	})
	return client
}

func Subscribe(topic string, qos byte, callback MQTT.MessageHandler) {
	if client == nil {
		New()
	}
	client.Subscribe(topic, qos, callback)
}

func Publish(topic string, qos byte, retained bool, payload any) error {
	if client == nil {
		New()
	}
	return client.Publish(topic, qos, retained, payload)
}

func GetClient() MQTT.Client {
	return client.C
}

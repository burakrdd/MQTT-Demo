package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func main() {
	mode := flag.String("mode", "", "publish or subscribe")
	topic := flag.String("topic", "", "MQTT topic")
	message := flag.String("message", "", "message payload for publish")
	broker := flag.String("broker", "ws://localhost:9001", "MQTT broker URL")
	clientID := flag.String("client-id", "", "MQTT client ID")
	qos := flag.Int("qos", 1, "MQTT QoS: 0, 1, or 2")
	retain := flag.Bool("retain", false, "retain published message")

	flag.Parse()

	if *mode != "publish" && *mode != "subscribe" {
		log.Fatal(`-mode is required and must be "publish" or "subscribe"`)
	}

	if *topic == "" {
		log.Fatal("-topic is required")
	}

	if *qos < 0 || *qos > 2 {
		log.Fatal("-qos must be 0, 1, or 2")
	}

	id := *clientID
	if id == "" {
		id = fmt.Sprintf("mqtt-lab-cli-%d", time.Now().UnixNano())
	}

	opts := mqtt.NewClientOptions()
	opts.AddBroker(*broker)
	opts.SetUsername("admin")
	opts.SetPassword("123Test")
	opts.SetClientID(id)
	opts.SetCleanSession(true)
	opts.SetAutoReconnect(true)
	opts.SetConnectTimeout(10 * time.Second)

	client := mqtt.NewClient(opts)

	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatal("connect error:", token.Error())
	}

	defer client.Disconnect(250)

	switch *mode {
	case "publish":
		publish(client, *topic, *message, byte(*qos), *retain)

	case "subscribe":
		subscribe(client, *topic, byte(*qos))
	}
}

func publish(client mqtt.Client, topic, message string, qos byte, retain bool) {
	token := client.Publish(topic, qos, retain, message)

	if token.Wait() && token.Error() != nil {
		log.Fatal("publish error:", token.Error())
	}

	fmt.Println("Published")
	fmt.Println("Topic:  ", topic)
	fmt.Println("Message:", message)
	fmt.Println("QoS:    ", qos)
	fmt.Println("Retain: ", retain)
}

func subscribe(client mqtt.Client, topic string, qos byte) {
	token := client.Subscribe(topic, qos, func(c mqtt.Client, msg mqtt.Message) {
		fmt.Println()
		fmt.Println("Message received")
		fmt.Println("Topic:  ", msg.Topic())
		fmt.Println("Payload:", string(msg.Payload()))
		fmt.Println("QoS:    ", msg.Qos())
	})

	if token.Wait() && token.Error() != nil {
		log.Fatal("subscribe error:", token.Error())
	}

	fmt.Println("Subscribed")
	fmt.Println("Topic:", topic)
	fmt.Println("Waiting for messages... Press Ctrl+C to stop.")

	waitForShutdown()
}

func waitForShutdown() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	fmt.Println("\nCLI shutting down...")
}

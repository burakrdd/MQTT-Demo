package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type CommandRequest struct {
	RequestedBy string `json:"requestedBy"`
	Payload     string `json:"payload"`
}

type APIResponse struct {
	OK      bool   `json:"ok"`
	Topic   string `json:"topic,omitempty"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

func main() {
	brokerURL := "ws://localhost:9001"

	mqttClient := connectMQTT(brokerURL)
	defer mqttClient.Disconnect(250)

	subscribeToCommands(mqttClient)
	startHTTPServer(mqttClient)

	fmt.Println("Backend running.")
	fmt.Println("HTTP API: http://localhost:8080")
	fmt.Println("MQTT broker:", brokerURL)
	fmt.Println("Press Ctrl+C to stop.")

	waitForShutdown()
}

func connectMQTT(brokerURL string) mqtt.Client {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(brokerURL)
	opts.SetUsername("admin")
	opts.SetPassword("123Test")
	opts.SetClientID("mqtt-lab-backend")
	opts.SetCleanSession(true)
	opts.SetAutoReconnect(true)
	opts.SetConnectTimeout(5 * time.Second)

	client := mqtt.NewClient(opts)

	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatal("MQTT connect error:", token.Error())
	}

	fmt.Println("Connected to MQTT broker:", brokerURL)

	return client
}

func subscribeToCommands(client mqtt.Client) {
	commandTopic := "drones/+/commands/+"

	token := client.Subscribe(commandTopic, 1, func(c mqtt.Client, msg mqtt.Message) {
		fmt.Println()
		fmt.Println("MQTT command received")
		fmt.Println("Topic:  ", msg.Topic())
		fmt.Println("Payload:", string(msg.Payload()))

		parts := strings.Split(msg.Topic(), "/")
		if len(parts) != 4 {
			fmt.Println("Invalid command topic:", msg.Topic())
			return
		}

		droneID := parts[1]
		command := parts[3]

		statusTopic := fmt.Sprintf("drones/%s/status", droneID)
		statusPayload := fmt.Sprintf(
			`{"droneId":"%s","command":"%s","status":"received"}`,
			droneID,
			command,
		)

		if pubToken := c.Publish(statusTopic, 1, false, statusPayload); pubToken.Wait() && pubToken.Error() != nil {
			fmt.Println("MQTT publish status error:", pubToken.Error())
			return
		}

		fmt.Println("Status published:", statusTopic)
	})

	if token.Wait() && token.Error() != nil {
		log.Fatal("MQTT subscribe error:", token.Error())
	}

	fmt.Println("Subscribed to MQTT topic:", commandTopic)
}

func startHTTPServer(client mqtt.Client) {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, APIResponse{
			OK:      true,
			Message: "backend is running",
		})
	})

	mux.HandleFunc("/drones/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIResponse{
				OK:    false,
				Error: "method not allowed",
			})
			return
		}

		// Expected path:
		// /drones/{droneId}/commands/{command}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) != 4 || parts[0] != "drones" || parts[2] != "commands" {
			writeJSON(w, http.StatusBadRequest, APIResponse{
				OK:    false,
				Error: "expected path: /drones/{droneId}/commands/{command}",
			})
			return
		}

		droneID := parts[1]
		command := parts[3]

		var req CommandRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, APIResponse{
				OK:    false,
				Error: "invalid JSON body",
			})
			return
		}

		topic := fmt.Sprintf("drones/%s/commands/%s", droneID, command)

		messageBytes, err := json.Marshal(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, APIResponse{
				OK:    false,
				Error: "failed to encode message",
			})
			return
		}

		token := client.Publish(topic, 1, false, messageBytes)
		if token.Wait() && token.Error() != nil {
			writeJSON(w, http.StatusInternalServerError, APIResponse{
				OK:    false,
				Error: token.Error().Error(),
			})
			return
		}

		writeJSON(w, http.StatusOK, APIResponse{
			OK:      true,
			Topic:   topic,
			Message: string(messageBytes),
		})
	})

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	go func() {
		fmt.Println("HTTP server listening on :8080")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("HTTP server error:", err)
		}
	}()
}

func writeJSON(w http.ResponseWriter, statusCode int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Println("write JSON error:", err)
	}
}

func waitForShutdown() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	fmt.Println("\nBackend shutting down...")
}

package kafka

import kafkago "github.com/segmentio/kafka-go"

func NewReader(broker string) *kafkago.Reader {
	return kafkago.NewReader(kafkago.ReaderConfig{
		Brokers: []string{broker},
		Topic:   "match_updates",
		GroupID: "score-consumer",
	})
}

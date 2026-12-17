package kafka

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	kafkago "github.com/segmentio/kafka-go"
)

func TestConsumeOneCommitsOffsetToKafka(t *testing.T) {
	broker := os.Getenv("KAFKA_TEST_BROKER")
	if broker == "" {
		t.Skip("set KAFKA_TEST_BROKER to run against local Kafka")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	topic := fmt.Sprintf("issue32-offset-test-%d", time.Now().UnixNano())
	groupID := topic + "-group"
	addr := kafkago.TCP(broker)
	client := &kafkago.Client{Addr: addr}

	created, err := client.CreateTopics(ctx, &kafkago.CreateTopicsRequest{
		Topics: []kafkago.TopicConfig{{
			Topic:             topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		}},
	})
	if err != nil {
		t.Fatalf("create test topic: %v", err)
	}
	if err := created.Errors[topic]; err != nil {
		t.Fatalf("create test topic %s: %v", topic, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		deleted, err := client.DeleteTopics(cleanupCtx, &kafkago.DeleteTopicsRequest{
			Topics: []string{topic},
		})
		if err != nil {
			t.Errorf("delete test topic: %v", err)
			return
		}
		if err := deleted.Errors[topic]; err != nil {
			t.Errorf("delete test topic %s: %v", topic, err)
		}
	})

	writer := &kafkago.Writer{Addr: addr, Topic: topic}
	defer writer.Close()

	if err := writer.WriteMessages(ctx, kafkago.Message{
		Key:   []byte("1001"),
		Value: []byte(`{"match_id":1001,"type":"SCORE_UPDATE","score":"3-1","minute":78,"seq":52}`),
	}); err != nil {
		t.Fatalf("publish test event: %v", err)
	}

	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:        []string{broker},
		Topic:          topic,
		GroupID:        groupID,
		StartOffset:    kafkago.FirstOffset,
		CommitInterval: 0,
	})
	defer reader.Close()

	calls := 0
	processor := eventProcessorFunc(func(_ context.Context, event models.Event) error {
		calls++
		if event.MatchID != 1001 || event.Type != models.EventScoreUpdate {
			return fmt.Errorf("unexpected event: %+v", event)
		}
		return nil
	})

	if err := consumeOne(ctx, reader, processor); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("processor called %d times, want 1", calls)
	}

	offsets, err := client.OffsetFetch(ctx, &kafkago.OffsetFetchRequest{
		GroupID: groupID,
		Topics:  map[string][]int{topic: {0}},
	})
	if err != nil {
		t.Fatalf("read committed offset: %v", err)
	}
	if offsets.Error != nil {
		t.Fatalf("read offsets for group %s: %v", groupID, offsets.Error)
	}

	partitions := offsets.Topics[topic]
	if len(partitions) != 1 || partitions[0].Partition != 0 {
		t.Fatalf("expected offset for partition 0, got %+v", partitions)
	}
	if err := partitions[0].Error; err != nil {
		t.Fatalf("read offset for partition 0: %v", err)
	}
	if got := partitions[0].CommittedOffset; got != 1 {
		t.Fatalf("committed offset = %d, want 1", got)
	}
}

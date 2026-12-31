package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func Run(ctx context.Context, app *service.App) error {
	if app.Config.RabbitURL == "" {
		return runLocal(ctx, app)
	}
	for ctx.Err() == nil {
		err := runRabbit(ctx, app)
		if ctx.Err() != nil {
			return nil
		}
		slog.Error("queue disconnected; outbox remains durable", "error", err)
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
	return nil
}
func runLocal(ctx context.Context, app *service.App) error {
	if app.Config.Env != "local" {
		return fmt.Errorf("database-only queue is limited to local development")
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := Recover(ctx, app); err != nil {
				slog.Error("task recovery failed", "error", err)
				continue
			}
			var task model.AsyncTask
			err := app.DB.WithContext(ctx).Where("status = 'queued'").Order("id ASC").Take(&task).Error
			if err == gorm.ErrRecordNotFound {
				continue
			}
			if err != nil {
				slog.Error("queue read failed", "error", err)
				continue
			}
			jobCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
			err = app.RunTask(jobCtx, task.TaskID)
			cancel()
			if err != nil {
				slog.Error("task interrupted", "task_id", task.TaskID, "error", err)
			} else {
				_ = app.DB.WithContext(ctx).Model(&model.Outbox{}).Where("task_id = ? AND status = 0", task.TaskID).Updates(map[string]any{"status": 1, "published_at": service.Now()}).Error
			}
		}
	}
}
func runRabbit(ctx context.Context, app *service.App) error {
	connection, err := amqp.DialConfig(app.Config.RabbitURL, amqp.Config{Dial: func(network, address string) (net.Conn, error) {
		return net.DialTimeout(network, address, 5*time.Second)
	}, Heartbeat: 10 * time.Second})
	if err != nil {
		return fmt.Errorf("RabbitMQ connection unavailable")
	}
	defer connection.Close()
	pub, err := connection.Channel()
	if err != nil {
		return err
	}
	defer pub.Close()
	sub, err := connection.Channel()
	if err != nil {
		return err
	}
	defer sub.Close()
	if err := pub.ExchangeDeclare("erp.dlx", "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := pub.QueueDeclare("erp.tasks.dlq", true, false, false, false, amqp.Table{"x-queue-type": "quorum"}); err != nil {
		return err
	}
	if err := pub.QueueBind("erp.tasks.dlq", "failed", "erp.dlx", false, nil); err != nil {
		return err
	}
	if _, err := pub.QueueDeclare("erp.tasks", true, false, false, false, amqp.Table{"x-queue-type": "quorum", "x-dead-letter-exchange": "erp.dlx", "x-dead-letter-routing-key": "failed"}); err != nil {
		return err
	}
	if err := pub.Confirm(false); err != nil {
		return err
	}
	confirm := pub.NotifyPublish(make(chan amqp.Confirmation, 1))
	if err := sub.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := sub.Consume("erp.tasks", "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	publisherDone := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				publisherDone <- nil
				return
			case <-ticker.C:
				if err := Recover(runCtx, app); err != nil {
					publisherDone <- err
					return
				}
				if err := publish(runCtx, app, pub, confirm); err != nil {
					publisherDone <- err
					return
				}
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-publisherDone:
			return err
		case delivery, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("RabbitMQ consumer closed")
			}
			var body struct {
				TaskID string `json:"task_id"`
			}
			if err := json.Unmarshal(delivery.Body, &body); err != nil || body.TaskID == "" {
				_ = delivery.Nack(false, false)
				continue
			}
			jobCtx, c := context.WithTimeout(ctx, 15*time.Minute)
			err := app.RunTask(jobCtx, body.TaskID)
			c()
			if err != nil {
				slog.Error("task execution interrupted", "task_id", body.TaskID, "error", err)
				_ = delivery.Nack(false, false)
			} else {
				if err := delivery.Ack(false); err != nil {
					return err
				}
			}
		}
	}
}
func publish(ctx context.Context, app *service.App, ch *amqp.Channel, confirm <-chan amqp.Confirmation) error {
	return app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.Outbox
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = 0 AND (available_at IS NULL OR available_at <= ?)", time.Now().UTC()).Order("id ASC").Limit(20).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if err := ch.PublishWithContext(ctx, "", "erp.tasks", false, false, amqp.Publishing{DeliveryMode: amqp.Persistent, ContentType: "application/json", MessageId: strconv.FormatUint(row.ID, 10), Body: row.PayloadJSON}); err != nil {
				return err
			}
			timer := time.NewTimer(5 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case confirmation, ok := <-confirm:
				timer.Stop()
				if !ok || !confirmation.Ack {
					return fmt.Errorf("RabbitMQ publish was not confirmed")
				}
			case <-timer.C:
				return fmt.Errorf("RabbitMQ publisher confirmation timed out")
			}
			if err := tx.Model(&row).Updates(map[string]any{"status": 1, "published_at": service.Now()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func Recover(ctx context.Context, app *service.App) error {
	return app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A hard crash after cancel can leave a processing AI hold behind. Wait for
		// the execution lease to expire before refunding, so a live request settles first.
		var canceled []model.AsyncTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("biz = 'ai.text' AND status = 'canceled' AND lease_until < ?", time.Now().UTC()).Limit(100).Find(&canceled).Error; err != nil {
			return err
		}
		for _, task := range canceled {
			var items []model.AsyncTaskItem
			if err := tx.Where("task_id = ? AND status = 0", task.TaskID).Find(&items).Error; err != nil {
				return err
			}
			for _, item := range items {
				if err := app.SettleBeans(tx, task.UserID, fmt.Sprintf("ai:%d", item.TargetID), false); err != nil {
					return err
				}
				if err := tx.Model(&model.AiTask{}).Where("id = ? AND user_id = ? AND status IN ?", item.TargetID, task.UserID, []string{"pending", "processing"}).Update("status", "canceled").Error; err != nil {
					return err
				}
			}
			if err := tx.Model(&task).Updates(map[string]any{"lease_until": nil, "lease_owner": ""}).Error; err != nil {
				return err
			}
		}
		var tasks []model.AsyncTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = 'running' AND lease_until < ?", time.Now().UTC()).Limit(100).Find(&tasks).Error; err != nil {
			return err
		}
		for _, task := range tasks {
			if err := tx.Model(&task).Where("status = 'running' AND lease_until < ?", time.Now().UTC()).Updates(map[string]any{"status": "queued", "lease_owner": "", "lease_until": nil}).Error; err != nil {
				return err
			}
			if err := tx.Create(&model.Outbox{Topic: task.Biz, TaskID: task.TaskID, PayloadJSON: model.Encode(map[string]string{"task_id": task.TaskID, "trace_id": task.TraceID}), AvailableAt: service.Now()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

package notify

import (
	"context"

	"github.com/joekings2k/staypass-be/internal/platform/logger"
)

type ClaimLinkMessage struct {
	Phone      string
	FullName   string
	EstateName string
	Link       string
}

type Sender interface {
	SendClaimLink(ctx context.Context, msg ClaimLinkMessage) error
}

type LogSender struct{}

func NewLogSender() *LogSender { return &LogSender{} }

func (LogSender) SendClaimLink(ctx context.Context, msg ClaimLinkMessage) error {
	logger.LoggerFrom(ctx).Info("claim link (dev: not actually sent)",
		"phone", msg.Phone,
		"full_name", msg.FullName,
		"estate", msg.EstateName,
		"link", msg.Link,
	)
	return nil
}

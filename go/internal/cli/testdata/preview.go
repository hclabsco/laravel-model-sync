package models

type MessageReplyPreview struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

type Message struct {
	ID      int64
	ReplyTo *MessageReplyPreview `json:"reply_to,omitempty" db:"-"`
}

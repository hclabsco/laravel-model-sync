package models

import "go.laravel.com/model"

func (MessageReplyPreview) TableName() string { return "summaries" }

type Author struct {
	ID int64 `json:"id"`
}

type Topic struct {
	ID int64 `json:"id"`
}

type Channel struct {
	ID int64 `json:"id"`
}

type Thread struct {
	ID      int64
	Cached  *Author  `db:"-"`
	Authors []Author `model:"has_many"`
	Channel *Channel `db:"-"`
}

func Channels() {
	_ = model.Query[Channel]()
}

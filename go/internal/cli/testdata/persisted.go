package models

import (
	"context"
	"reflect"

	"go.laravel.com/model"
)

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

type Account struct {
	ID int64 `json:"id"`
}

type Member = Account

func Members() {
	_ = model.Query[Member]()
}

type Label struct {
	ID int64 `json:"id"`
}

type Tag = Label

type Cached struct {
	Account *Account `db:"-"`
	Label   *Label   `db:"-"`
	Tags    []Tag    `model:"has_many"`
}

type Comment struct {
	ID int64 `json:"id"`
}

type Comments []Comment

type Reader struct {
	ID int64 `json:"id"`
}

type Editor struct {
	ID int64 `json:"id"`
}

type Reviewer struct {
	ID int64 `json:"id"`
}

type Post struct {
	ID       int64
	Cached   *Comment  `db:"-"`
	Comments Comments  `model:"has_many"`
	Reader   *Reader   `db:"-"`
	Reviewer *Reviewer `db:"-"`
	Editor   *Editor   `db:"-"`
}

func LoadPeople(ctx context.Context) {
	_, _ = model.FindAll(ctx, reflect.TypeFor[Reader](), []any{1})
	_, _ = model.FindAll(ctx, reflect.TypeOf(Editor{}), []any{2})
	_, _ = model.FindAll(ctx, reflect.ValueOf(Reviewer{}).Type(), []any{3})
}

package profile

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"server/internal/discover"
	"server/internal/errors"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

const (
	pageSize     = 40
	maxImageSize = 20 << 20
)

// imageTypes are the files that browsers can show.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// messageID returns 0 for anything that is not the ID of a message.
func messageID(value string) int {
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id < 0 {
		return 0
	}
	return int(id)
}

func (p *Provider) Fetch(ctx context.Context, ref, before string) (*discover.Page, error) {
	if before != "" && messageID(before) == 0 {
		return nil, errors.WrapBadRequest(fmt.Errorf("invalid cursor %q", before))
	}
	account, chat, err := p.open(ctx, ref)
	if err != nil {
		return nil, err
	}
	page, err := account.page(pageKey{chat, before}, func() (*discover.Page, error) {
		return account.search(ctx, chat, messageID(before))
	})
	return page, translate(err)
}

// search finds images that were sent as photos and as files. Telegram has no
// filter for both, so there are two searches, and the page ends where the first
// of them does.
func (a *account) search(ctx context.Context, chat chatRef, before int) (*discover.Page, error) {
	var messages []*tg.Message
	var chats []tg.ChatClass
	complete, reached := true, 0
	for _, filter := range []tg.MessagesFilterClass{&tg.InputMessagesFilterPhotos{}, &tg.InputMessagesFilterDocument{}} {
		result, err := a.api.MessagesSearch(ctx, &tg.MessagesSearchRequest{Peer: chat.peer(), Filter: filter, OffsetID: before, Limit: pageSize})
		if err != nil {
			return nil, err
		}
		found, foundChats, more := unpack(result)
		chats = append(chats, foundChats...)
		if more {
			complete = false
			reached = max(reached, found[len(found)-1].GetID())
		}
		for _, message := range found {
			if message, ok := message.(*tg.Message); ok {
				messages = append(messages, message)
			}
		}
	}
	messages = slices.DeleteFunc(messages, func(message *tg.Message) bool { return message.ID < reached })
	slices.SortFunc(messages, func(a, b *tg.Message) int { return b.ID - a.ID })
	messages = slices.CompactFunc(messages, func(a, b *tg.Message) bool { return a.ID == b.ID })

	page := &discover.Page{}
	if !complete {
		// Do not split an album: a page has to have everything since its start.
		if last := len(messages) - 1; last >= 0 && messages[0].Date != messages[last].Date {
			oldest := messages[last].Date
			messages = slices.DeleteFunc(messages, func(message *tg.Message) bool { return message.Date == oldest })
			reached = messages[len(messages)-1].ID
		}
		page.Before = strconv.Itoa(reached)
	}
	if len(messages) > 0 {
		page.Until = posted(messages[0])
		if !complete { // Otherwise the page has everything since the beginning.
			page.Since = posted(messages[len(messages)-1])
		}
	}
	for _, message := range messages {
		if item, location, ok := image(chat, message, chats); ok {
			a.setFile(item.MediaURL, location)
			page.Items = append(page.Items, item)
		}
	}
	sortItems(page.Items)
	return page, nil
}

func posted(message *tg.Message) time.Time { return time.Unix(int64(message.Date), 0).UTC() }

// unpack also tells whether there are older messages.
func unpack(result tg.MessagesMessagesClass) (messages []tg.MessageClass, chats []tg.ChatClass, more bool) {
	switch result := result.(type) {
	case *tg.MessagesMessages:
		return result.Messages, result.Chats, false
	case *tg.MessagesMessagesSlice:
		return result.Messages, result.Chats, len(result.Messages) > 0 && result.OffsetIDOffset+len(result.Messages) < result.Count
	case *tg.MessagesChannelMessages:
		return result.Messages, result.Chats, len(result.Messages) > 0 && result.OffsetIDOffset+len(result.Messages) < result.Count
	}
	return nil, nil, false
}

// image returns the image of a message and where its file is.
func image(chat chatRef, message *tg.Message, chats []tg.ChatClass) (discover.Item, tg.InputFileLocationClass, bool) {
	item := discover.Item{
		ID:       strconv.Itoa(message.ID),
		URL:      messageURL(chat, message.ID, chats),
		Caption:  message.Message,
		PostedAt: posted(message),
		Width:    800, // If Telegram does not tell.
		Height:   800,
	}
	var location tg.InputFileLocationClass
	var fileID int64
	switch media := message.Media.(type) {
	case *tg.MessageMediaPhoto:
		photo, ok := media.Photo.(*tg.Photo)
		if !ok || media.TTLSeconds != 0 { // Images that disappear must not stay here.
			return item, nil, false
		}
		thumb, width, height := largest(photo.Sizes)
		if thumb == "" {
			return item, nil, false
		}
		fileID, item.Width, item.Height = photo.ID, width, height
		location = &tg.InputPhotoFileLocation{ID: photo.ID, AccessHash: photo.AccessHash, FileReference: photo.FileReference, ThumbSize: thumb}
	case *tg.MessageMediaDocument:
		document, ok := media.Document.(*tg.Document)
		if !ok || media.TTLSeconds != 0 || !imageTypes[document.MimeType] || document.Size > maxImageSize {
			return item, nil, false
		}
		for _, attribute := range document.Attributes {
			switch attribute := attribute.(type) {
			case *tg.DocumentAttributeSticker, *tg.DocumentAttributeCustomEmoji:
				return item, nil, false
			case *tg.DocumentAttributeImageSize:
				if attribute.W > 0 && attribute.H > 0 {
					item.Width, item.Height = attribute.W, attribute.H
				}
			}
		}
		fileID = document.ID
		location = &tg.InputDocumentFileLocation{ID: document.ID, AccessHash: document.AccessHash, FileReference: document.FileReference}
	default:
		return item, nil, false
	}
	// Only changes with the file, unlike its location.
	item.MediaURL = fmt.Sprintf("%s/%d/%d", chat, message.ID, fileID)
	return item, location, true
}

func largest(sizes []tg.PhotoSizeClass) (thumb string, width, height int) {
	for _, size := range sizes {
		switch size := size.(type) {
		case *tg.PhotoSize:
			if size.W*size.H > width*height {
				thumb, width, height = size.Type, size.W, size.H
			}
		case *tg.PhotoSizeProgressive:
			if size.W*size.H > width*height {
				thumb, width, height = size.Type, size.W, size.H
			}
		}
	}
	return thumb, width, height
}

// messageURL is empty for chats whose messages have no address.
func messageURL(chat chatRef, id int, chats []tg.ChatClass) string {
	if !chat.isChannel() {
		return ""
	}
	for _, found := range chats {
		if channel, ok := found.(*tg.Channel); ok && channel.ID == chat.id && channel.Username != "" {
			return fmt.Sprintf("https://t.me/%s/%d", channel.Username, id)
		}
	}
	return fmt.Sprintf("https://t.me/c/%d/%d", chat.id, id)
}

func (p *Provider) Find(ctx context.Context, ref, itemID string) (*discover.Item, error) {
	account, chat, err := p.open(ctx, ref)
	if err != nil {
		return nil, err
	}
	item, err := account.find(ctx, chat, messageID(itemID))
	return item, translate(err)
}

func (a *account) find(ctx context.Context, chat chatRef, id int) (*discover.Item, error) {
	if id == 0 {
		return nil, errors.ErrNotFound
	}
	ids := []tg.InputMessageClass{&tg.InputMessageID{ID: id}}
	var result tg.MessagesMessagesClass
	var err error
	if chat.isChannel() {
		result, err = a.api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{Channel: chat.channel(), ID: ids})
	} else {
		result, err = a.api.MessagesGetMessages(ctx, ids)
	}
	if err != nil {
		return nil, err
	}
	messages, chats, _ := unpack(result)
	for _, message := range messages {
		if message, ok := message.(*tg.Message); ok && message.ID == id && chat.has(message) {
			if item, location, ok := image(chat, message, chats); ok {
				a.setFile(item.MediaURL, location)
				return &item, nil
			}
		}
	}
	return nil, errors.ErrNotFound
}

func (p *Provider) Download(ctx context.Context, item *discover.Item) ([]byte, error) {
	parts := strings.Split(item.MediaURL, "/")
	if len(parts) != 3 {
		return nil, errors.ErrNotFound
	}
	account, chat, err := p.open(ctx, parts[0])
	if err != nil {
		return nil, err
	}
	select {
	case account.downloads <- struct{}{}:
		defer func() { <-account.downloads }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	location := account.file(item.MediaURL)
	if location != nil {
		data, err := account.download(ctx, location)
		if !tgerr.Is(err, "FILE_REFERENCE_EXPIRED", "FILE_REFERENCE_INVALID", "FILE_REFERENCE_EMPTY") {
			return data, translate(err)
		}
	}
	// Locations expire after some hours.
	current, err := account.find(ctx, chat, messageID(parts[1]))
	if err != nil {
		return nil, translate(err)
	}
	if current.MediaURL != item.MediaURL {
		return nil, errors.ErrNotFound // The image was replaced.
	}
	data, err := account.download(ctx, account.file(item.MediaURL))
	return data, translate(err)
}

func (a *account) download(ctx context.Context, location tg.InputFileLocationClass) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var file limitedBuffer
	if _, err := downloader.NewDownloader().Download(a.api, location).Stream(ctx, &file); err != nil {
		return nil, err
	}
	return file.Bytes(), nil
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(data []byte) (int, error) {
	if b.Len()+len(data) > maxImageSize {
		return 0, stderrors.New("the image is too large")
	}
	return b.Buffer.Write(data)
}

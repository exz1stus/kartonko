package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"tgbot/internal/env"
	"tgbot/internal/groups"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type Tag struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type Image struct {
	ID       uint
	Hash     string   `json:"hash"`
	Filename string   `json:"filename"`
	Tags     []string `json:"tags"`
	Format   string   `json:"format"`
	Width    uint     `json:"width"`
	Height   uint     `json:"height"`
}

// Set in main, so that tests run without them.
var API_ORIGIN, API_LOCAL string

const PAGE_SIZE = 30

// Not 0: the library leaves that out, and Telegram then caches for 300 seconds.
const INLINE_CACHE_SECONDS = 5

func searchImages(query string, cursor int) ([]Image, error) {
	url := fmt.Sprintf("%s/image?cursor=%d&limit=%d&text=%s", API_LOCAL, cursor, PAGE_SIZE, url.QueryEscape(query))

	client := http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bad status %d", resp.StatusCode)
	}

	var res []Image
	err = json.NewDecoder(resp.Body).Decode(&res)
	return res, err
}

func handleInlineQuery(bot *tgbotapi.BotAPI, update tgbotapi.Update) {
	query := update.InlineQuery.Query

	offset, err := 0, error(nil)

	if update.InlineQuery.Offset != "" {
		offset, err = strconv.Atoi(update.InlineQuery.Offset)
		if err != nil {
			offset = 0
		}
	}

	fmt.Printf("Query:%s, offset: %d\n", query, offset)
	images, err := searchImages(query, offset)
	if err != nil {
		fmt.Println("Search error:", err)
	}

	// Answer even without images: otherwise Telegram keeps showing the results
	// of the previous query.
	println(len(images), " images found")

	results := []tgbotapi.InlineQueryResultPhoto{}

	for _, img := range images {
		// By ID, because an image can have no name.
		source := fmt.Sprintf("%s/image/%d", API_ORIGIN, img.ID)
		photo := tgbotapi.NewInlineQueryResultPhotoWithThumb(
			fmt.Sprintf("%d", img.ID),
			source+"/raw",
			source+"/thumb",
		)
		photo.Title = img.Filename
		photo.Caption = img.Filename
		results = append(results, photo)
		// print(img.Filename, img.ID, " added\n")
	}

	nextOffset := ""
	if len(images) == PAGE_SIZE {
		nextOffset = fmt.Sprint(offset + PAGE_SIZE)
	}

	inlineConf := tgbotapi.InlineConfig{
		InlineQueryID: update.InlineQuery.ID,
		Results:       make([]interface{}, len(results)),
		CacheTime:     INLINE_CACHE_SECONDS,
		NextOffset:    nextOffset,
		IsPersonal:    false,
	}

	for i, result := range results {
		inlineConf.Results[i] = result
	}

	resp, err := bot.Request(inlineConf)
	if err != nil {
		fmt.Println("Telegram request error:", err)
		return
	}

	if !resp.Ok {
		fmt.Println("Telegram API error:", resp.Description)
	}
}

var helloMessage string = "загружати картонкі: kartonko.lol\nшукати картонкі в тг @kartonkobot <запит>"

func handleMessage(bot *tgbotapi.BotAPI, update tgbotapi.Update) {
	msg := tgbotapi.NewMessage(update.Message.Chat.ID, helloMessage)
	msg.ReplyToMessageID = update.Message.MessageID
	bot.Send(msg)
}

func main() {
	API_ORIGIN = env.GetEnvString("API_ORIGIN")
	API_LOCAL = env.GetEnvString("API_LOCAL")

	bot, err := tgbotapi.NewBotAPI(env.GetEnvString("BOT_TOKEN"))
	if err != nil {
		panic(err)
	}

	forwarder := groups.NewForwarder(API_LOCAL, bot.Token)

	fmt.Print("Bot is running...\n")
	for offset := 0; ; {
		updates, err := getUpdates(bot, offset)
		if err != nil {
			// The address in the error has the token.
			var withAddress *url.Error
			if errors.As(err, &withAddress) {
				err = withAddress.Err
			}
			fmt.Println("Telegram updates error:", err)
			time.Sleep(3 * time.Second)
			continue
		}
		for _, raw := range updates {
			var update tgbotapi.Update
			if err := json.Unmarshal(raw, &update); err != nil {
				// The ID is still needed to get past this update.
				fmt.Println("Unexpected update:", err)
			}
			offset = max(offset, update.UpdateID+1)
			handleUpdate(bot, forwarder, update, raw)
		}
	}
}

// getUpdates waits for updates and returns them as Telegram sent them, because
// the library does not know all fields.
func getUpdates(bot *tgbotapi.BotAPI, offset int) ([]json.RawMessage, error) {
	params := tgbotapi.Params{
		"timeout":         "60",
		"allowed_updates": `["message","edited_message","inline_query","my_chat_member"]`,
	}
	params.AddNonZero("offset", offset)
	response, err := bot.MakeRequest("getUpdates", params)
	if err != nil {
		return nil, err
	}
	var updates []json.RawMessage
	return updates, json.Unmarshal(response.Result, &updates)
}

func handleUpdate(bot *tgbotapi.BotAPI, forwarder *groups.Forwarder, update tgbotapi.Update, raw json.RawMessage) {
	if update.InlineQuery != nil {
		handleInlineQuery(bot, update)
		return
	}
	message := update.Message
	if message != nil && message.Chat.IsPrivate() {
		handleMessage(bot, update)
		return
	}
	// Images that this bot was used to post are already uploaded.
	if message != nil && message.ViaBot != nil && message.ViaBot.ID == bot.Self.ID {
		return
	}
	chat := update.FromChat()
	if update.MyChatMember != nil {
		chat = &update.MyChatMember.Chat
	}
	if chat == nil || !(chat.IsGroup() || chat.IsSuperGroup()) {
		return
	}
	reply, err := forwarder.Forward(raw)
	if err != nil {
		fmt.Println("Group update error:", err)
		return
	}
	if reply != "" {
		if _, err := bot.Send(tgbotapi.NewMessage(chat.ID, reply)); err != nil {
			fmt.Println("Telegram reply error:", err)
		}
	}
}

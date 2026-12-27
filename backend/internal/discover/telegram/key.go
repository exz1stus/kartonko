package telegram

import "fmt"

// supergroupBase is what the Bot API subtracts from the negative ID of a channel.
const supergroupBase = 1_000_000_000_000

// ChannelKey is the discover key of a channel or supergroup, which share their
// IDs. The web preview, the bot and accounts all get the same one.
func ChannelKey(id int64) string { return fmt.Sprintf("telegram:channel:%d", id) }

// GroupKey is the discover key of a group that is no supergroup.
func GroupKey(id int64) string { return fmt.Sprintf("telegram:group:%d", id) }

// UserKey is the discover key of a private chat.
func UserKey(id int64) string { return fmt.Sprintf("telegram:user:%d", id) }

// botChatKey is the key of a chat with the ID that bots see.
func botChatKey(id int64) string {
	if id < -supergroupBase {
		return ChannelKey(-id - supergroupBase)
	}
	return GroupKey(-id)
}

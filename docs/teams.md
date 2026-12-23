# Teams

Manage Microsoft Teams — teams, channels, chats, and message search from the command line.

## Commands

### Teams

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `teams list` | List teams the signed-in user has joined | `--max` |
| `teams get` | Get a team by ID | `<team-id>` |

### Channels

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `teams channels list` | List channels in a team | `<team-id>` `--max` |
| `teams channels get` | Get a channel by ID | `<team-id>` `<channel-id>` |
| `teams channels create` | Create a standard channel | `<team-id>` `<name>` `--description` |
| `teams channels create-private` | Create a private channel | `<team-id>` `<name>` `--description` |
| `teams channels update` | Update channel name/description | `<team-id>` `<channel-id>` `--display-name` `--description` |
| `teams channels messages` | List messages in a channel | `<team-id>` `<channel-id>` `--max` |
| `teams channels post` | Post a message or file to a channel | `<team-id>` `<channel-id>` `[message]` `--file` or `--url` `--name` |
| `teams channels reply` | Reply to a channel message | `<team-id>` `<channel-id>` `<message-id>` `<reply>` |
| `teams channels members` | List members of a channel | `<team-id>` `<channel-id>` `--max` |
| `teams channels add-member` | Add a member to a private or shared channel | `<team-id>` `<channel-id>` `<user>` `--role` (member by default, or owner) |
| `teams channels update-member` | Update a member's role | `<team-id>` `<channel-id>` `<membership-id>` `<role>` |
| `teams channels replies` | List replies to a channel message | `<team-id>` `<channel-id>` `<message-id>` `--include` `--max` `--next-link` |
| `teams channels files` | List files shared in a channel | `<team-id>` `<channel-id>` `--max` `--next-link` |

### Chats

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `teams chats list` | List recent chats | `--topic` `--upn` `--all` `--max` |
| `teams chats get` | Get a chat by ID | `<chat-id>` |
| `teams chats create` | Create or get a chat | `<type>` `<members...>` `--topic` |
| `teams chats delete` | Delete a chat | `<chat-id>` |
| `teams chats update` | Update a group chat topic | `<chat-id>` `<topic>` |
| `teams chats messages` | List messages in a chat | `<chat-id>` `--max` |
| `teams chats send` | Send a message or file to a chat | `<chat-id>` `[message]` `--file` or `--url` `--name` |
| `teams chats send-self` | Send a message/note to yourself | `<message>` |
| `teams chats get-message` | Get a specific message | `<chat-id>` `<message-id>` |
| `teams chats update-message` | Update a chat message | `<chat-id>` `<message-id>` `<content>` |
| `teams chats delete-message` | Delete a chat message | `<chat-id>` `<message-id>` |
| `teams chats members` | List members of a chat | `<chat-id>` |
| `teams chats add-member` | Add a member to a chat | `<chat-id>` `<upn>` `--guest` |

### Search

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `teams search` | Search messages (KQL syntax) | `<query>` `--max` |
| `teams search-nl` | Search messages (natural language) | `<query>` `--conversation-id` |
| `teams members` | List members of a team | `<team-id>` `--max` |
| `teams presence` | Get a user's presence (default: you) | `[user]` |
| `teams dm` | Message a user directly, or send them a file | `<user>` `[message]` `--html` `--importance` `--file` `--url` |
| `teams message-formats` | Show supported rich message formatting | _(none)_ |

## Examples

```bash
# List all teams you belong to
a365 teams list

# List channels in a team, then read recent messages
a365 teams channels list TEAM_ID
a365 teams channels messages TEAM_ID CHANNEL_ID

# Post a message and reply to it
a365 teams channels post TEAM_ID CHANNEL_ID "Build is green"
a365 teams channels reply TEAM_ID CHANNEL_ID MSG_ID "Nice work!"

# Create a private channel and add a member
a365 teams channels create-private TEAM_ID "Secret Project"
a365 teams channels add-member TEAM_ID CHANNEL_ID alice@contoso.com

# Start a 1:1 chat and send a message
a365 teams chats create oneOnOne alice@contoso.com
a365 teams chats send CHAT_ID "Hey, got a minute?"

# Create a group chat with a topic
a365 teams chats create group alice@contoso.com bob@contoso.com --topic "Launch planning"

# Send yourself a quick note
a365 teams chats send-self "Remember to update the deck"

# Browse and manage chat messages
a365 teams chats messages CHAT_ID --max 10
a365 teams chats update-message CHAT_ID MSG_ID "Updated text"
a365 teams chats delete-message CHAT_ID MSG_ID

# Search for messages using KQL
a365 teams search "from:alice budget sent>=2025-01-01"

# Search using natural language
a365 teams search-nl "conversations about the Q3 roadmap"

# Message someone directly (creates the 1:1 chat if needed)
a365 teams dm alice@contoso.com "Can you review the deck?" --importance high

# Attach a file to a DM, chat, or channel post (local files up to 4 MB);
# the message becomes the caption
a365 teams dm alice@contoso.com "Latest numbers" --file ./q3.xlsx
a365 teams chats send CHAT_ID --url "https://contoso.sharepoint.com/sites/eng/Shared Documents/spec.docx"
a365 teams channels post TEAM_ID CHANNEL_ID "Meeting notes" --file ./notes.pdf

# Thread replies, channel files, team members, and presence
a365 teams channels replies TEAM_ID CHANNEL_ID MESSAGE_ID --include reactions
a365 teams channels files TEAM_ID CHANNEL_ID
a365 teams members TEAM_ID
a365 teams presence alice@contoso.com
```

# OneDrive Remote

Personal OneDrive file management. Also available as `a365 odr`.

## Commands

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `onedrive-remote info` | Get OneDrive drive info | _(none)_ |
| `onedrive-remote ls` | List files and folders | _(none)_ |
| `onedrive-remote search` | Search for files | `<query>` |
| `onedrive-remote get` | Get file/folder metadata | `--file-or-folder-id` or `--url` |
| `onedrive-remote cat` | Read a small text or binary file | `<file-id>` `--binary` |
| `onedrive-remote mkdir` | Create a folder | `<folder-name>` |
| `onedrive-remote write` | Create a text file | `<filename>` `<content-text>` |
| `onedrive-remote rename` | Rename a file or folder | `<file-or-folder-id>` `<new-name>` `<etag>` |
| `onedrive-remote mv` | Move a file or folder, optionally renaming it (async, unless given an ETag). Also `move` | `<item-id>` `<dest-folder-id>` `[etag]` `--new-name` |
| `onedrive-remote rm` | Delete a file or folder | `<file-or-folder-id>` `<etag>` |
| `onedrive-remote share` | Share a file or folder | `<file-or-folder-id>` `<emails...>` `--roles` (read\|write) |
| `onedrive-remote label` | Set or remove the sensitivity label on a file | `<file-id>` and `<label-id>` or `--remove`, `--justification` |
| `onedrive-remote labels` | List available sensitivity labels | _(none)_ |
| `onedrive-remote upload` | Upload a small local file (under 5 MB) | `<path>` `--name` `--parent-id` |
| `onedrive-remote cp` | Copy a file or folder (async) | `<item-id>` `<dest-folder-id>` `--new-name` |
| `onedrive-remote status` | Check async operation status | `<operation-token>` |

## Examples

```bash
# Get OneDrive info and list root contents
a365 odr info
a365 odr ls

# Search for a file
a365 odr search "quarterly report"

# Get metadata by ID or URL
a365 odr get --file-or-folder-id FILE_ID
a365 odr get --url "https://contoso-my.sharepoint.com/personal/..."

# Read a text file
a365 odr cat FILE_ID

# Create a folder and a text file
a365 odr mkdir "Project Notes"
a365 odr write "notes.txt" "Meeting notes from today"

# Rename a file
a365 odr rename FILE_ID "new-name.txt" ETAG

# Move a file or folder, then check the async move
a365 odr mv ITEM_ID DEST_FOLDER_ID
a365 odr status OPERATION_TOKEN

# Move a file at once, only if it has not changed since you read its ETag
a365 odr mv FILE_ID DEST_FOLDER_ID ETAG

# Delete a file (prompts for confirmation)
a365 odr rm FILE_ID ETAG

# Share a file with colleagues
a365 odr share FILE_ID alice@contoso.com bob@contoso.com --roles read

# Set a sensitivity label on a file, or remove it (prompts for confirmation)
a365 odr label FILE_ID LABEL_ID
a365 odr label FILE_ID --remove --justification "Published"

# Upload a local file, copy it, and check the async copy
a365 odr upload ./report.pdf --parent-id FOLDER_ID
a365 odr cp FILE_ID DEST_FOLDER_ID --new-name report-copy.pdf
a365 odr status OPERATION_TOKEN

# Read a binary file as base64
a365 odr cat FILE_ID --binary
```

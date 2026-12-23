# SharePoint

Manage SharePoint Online files and folders with Unix-style commands. Also available as `a365 sp`.

Files and folders are addressed by **document library ID** (also called a drive ID) and **item ID** (a DriveItem ID). Use `find` → `libs` → `ls` or `search` to discover them; `search` results carry the library ID in `parentReference.driveId`.

## Commands

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `sharepoint find` | Find SharePoint sites | `--query` `--cursor` |
| `sharepoint libs` | List document libraries in a site | `--site-id` `--default` `--cursor` |
| `sharepoint ls` | List folder contents | `<library-id>` `--folder-id` `--cursor` |
| `sharepoint get` | Get file/folder metadata | `<library-id>` `<item-id>` or `--url` |
| `sharepoint cat` | Read a small file | `<library-id>` `<file-id>` `--binary` |
| `sharepoint search` | Search for files or folders by name | `<query>` `--library-id` `--cursor` |
| `sharepoint mkdir` | Create a folder | `<library-id>` `<folder-name>` `--parent-id` |
| `sharepoint write` | Create a small text or binary file | `<library-id>` `<file-name>` `--parent-id` and one of `--content`, `--file`, `--content-base64` |
| `sharepoint upload` | Copy a file from a SharePoint or OneDrive URL into a library (server-side, async; for local files use `write --file`) | `<source-url>` `<library-id>` `--folder-id` `--file-name` |
| `sharepoint rm` | Delete a file or folder | `<library-id>` `<item-id>` `--etag` |
| `sharepoint mv` | Move a file or folder | `<src-library-id>` `<item-id>` `<dest-library-id>` `<dest-folder-id>` `--new-name` |
| `sharepoint cp` | Copy a file or folder (async) | `<src-library-id>` `<item-id>` `<dest-library-id>` `<dest-folder-id>` `--new-name` |
| `sharepoint rename` | Rename a file or folder | `<library-id>` `<item-id>` `<new-name>` `--etag` |
| `sharepoint share` | Share a file or folder with people | `<library-id>` `<item-id>` `--to` `--role` `--message` `--no-notify` |
| `sharepoint labels` | List available sensitivity labels | |
| `sharepoint label` | Set or remove the sensitivity label on a file | `<library-id>` `<file-id>` and `<label-id>` or `--remove`, `--justification` |
| `sharepoint status` | Check async operation status | `<operation-token>` |

## Examples

```bash
# Find a site, then its document libraries
a365 sp find --query "Engineering"
a365 sp libs --site-id SITE_ID

# Browse a library (root, then a subfolder)
a365 sp ls LIBRARY_ID
a365 sp ls LIBRARY_ID --folder-id FOLDER_ID

# Search by file name and read a file
a365 sp search "quarterly report"
a365 sp cat LIBRARY_ID FILE_ID

# Create a folder and write a file into it
a365 sp mkdir LIBRARY_ID "Meeting Notes"
a365 sp write LIBRARY_ID notes.txt --parent-id FOLDER_ID --content "# Notes"
a365 sp write LIBRARY_ID report.pdf --parent-id FOLDER_ID --file ./report.pdf   # local file, under 5 MB

# Copy a file from another SharePoint/OneDrive location into a library
a365 sp upload "https://contoso.sharepoint.com/sites/eng/Shared Documents/report.pdf" LIBRARY_ID

# Move, copy, and rename
a365 sp mv LIBRARY_A ITEM_ID LIBRARY_B FOLDER_ID
a365 sp cp LIBRARY_ID ITEM_ID LIBRARY_ID FOLDER_ID --new-name template-copy.xlsx
a365 sp rename LIBRARY_ID ITEM_ID "final.docx"

# Check status of an async copy
a365 sp status OPERATION_TOKEN

# Give two people edit access
a365 sp share LIBRARY_ID ITEM_ID --to alice@contoso.com --to bob@contoso.com --role write

# Apply a sensitivity label, or remove it (prompts for confirmation)
a365 sp labels
a365 sp label LIBRARY_ID FILE_ID LABEL_ID
a365 sp label LIBRARY_ID FILE_ID --remove --justification "Published"

# Delete a file (prompts for confirmation), optionally only if it is unchanged
a365 sp rm LIBRARY_ID ITEM_ID
a365 sp rm LIBRARY_ID ITEM_ID --etag ETAG

# Get metadata for a file by URL
a365 sp get --url "https://contoso.sharepoint.com/sites/eng/Shared Documents/spec.docx"
```

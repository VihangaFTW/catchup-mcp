# Catchup

Catchup is a local MCP server for Google Classroom.

## Status

The project is in early development and is not a high priority. Thus, it might be scrapped.

The first release is on track to support teacher mode only. Student mode follows in a subsequent release.

## Setup

### Create a Google OAuth client

The server signs in to Google with an OAuth client that you create once.

1. Create a project in the [Google Cloud Console](https://console.cloud.google.com) and enable the Google Classroom API.
2. Configure the OAuth consent screen. If the screen stays in testing mode, add your Google account as a test user.
3. Create an OAuth client ID with the application type "Desktop app".
4. Save the client ID and the client secret in a JSON file named `center.json` in the catchup config directory:

| OS | Path |
|---|---|
| Linux | `~/.config/catchup/center.json` |
| macOS | `~/Library/Application Support/catchup/center.json` |
| Windows | `%AppData%\catchup\center.json` |

The file is named the center file and has this format:

```json
{
  "client_id": "your-client-id.apps.googleusercontent.com",
  "client_secret": "your-client-secret"
}
```

### Start the server

The server reads its settings from environment variables.

| Variable | Purpose |
|---|---|
| `CATCHUP_CENTER_FILE` | The path to the center file. The default value is `center.json` in the catchup config directory. |
| `CATCHUP_MODE` | The mode of the install. The default value is `teacher` and it is the only supported mode. |
| `CATCHUP_TIMEZONE` | An IANA timezone name such as `Asia/Colombo`. The default value is the local timezone. |
| `CATCHUP_WEEK_START` | The first day of a calendar week, such as `sunday`. The default value is `monday`. |
| `CATCHUP_DEMO` | Set to `1` to use the built-in demo center instead of Google. This mode needs no center file and no sign-in. |

Start the server and keep the terminal open:

```bash
go run ./cmd/catchup-mcp
```

The server listens on `http://127.0.0.1:8080/mcp`.

### Connect Claude Code

Add the server to Claude Code from a second terminal:

```bash
claude mcp add --scope user --transport http catchup http://127.0.0.1:8080/mcp
```

The `--scope user` option makes the server available in every folder. Without this option, Claude Code loads the server only in the folder where you ran the command.

Start a new Claude Code session after this command. Then confirm that `catchup` shows as connected:

```bash
claude mcp list
```

## Tools

Teacher mode has these tools:

| Tool | Question it answers |
|---|---|
| `list_classes` | Which classes am I in? |
| `list_topics` | Which topics does a class have? |
| `list_course_work` | Which coursework does a class have? |
| `get_course_work` | What are the details and attachments of one coursework item? |
| `search_resources` | Where is the file or link about a subject? |
| `missing_submissions` | Which students have outstanding work? |

Teacher mode also has these write tools. The first five match the write tools of the official Google Classroom MCP server:

| Tool | What it does |
|---|---|
| `create_course_work` | Creates an assignment or a question in a class. |
| `update_course_work` | Changes the title, the description, the due date or the points of coursework. |
| `create_topic` | Adds a topic to a class. |
| `create_announcement` | Posts an announcement to a class. |
| `create_course_work_rubric` | Adds a rubric to coursework. |
| `delete_course_work` | Deletes coursework and its student submissions. |
| `delete_announcement` | Deletes an announcement. |
| `delete_topic` | Deletes a topic. The posts in it stay in the class without a topic. |

New coursework and announcements start as drafts. They go to students at once only when you ask to publish them. `update_course_work` can publish a draft later.

The write tools need permission to change coursework, announcements and topics. After an update that adds them, the server asks you to sign in again and accept the new permissions.

Google lets an OAuth client change only the coursework that the same client created. Therefore, `update_course_work`, `create_course_work_rubric` and `delete_course_work` work only on coursework that Catchup created, and `delete_announcement` works only on announcements that Catchup created. They cannot change what a teacher made in Classroom. Google cannot restore deleted items, so your MCP client asks before it runs a delete tool. Rubrics also need a Google Workspace for Education Plus license for you and for the class owner.

Student mode stays read-only.

Student mode will add these tools in a later release:

| Tool | Question it answers |
|---|---|
| `what_did_i_miss` | What was posted or due while I was away? |
| `pending_work` | Which coursework is due soon or overdue? |

`missing_submissions` accepts a due date as `YYYY-MM-DD`, `today`, `yesterday`, `this week`, `last week`, `next week`, `this month`, `last month`, `last N days`, `last N weeks`, or two of these joined by `to`.

A result that is longer than 16,000 characters ends with a cursor. Call the tool again with the same arguments and the cursor to get the next part.

The server keeps Google responses in memory for 5 minutes. A new sign-in clears this cache.

Tools from the official MCP server:

- `list_courses`
- `list_course_work_submissions`
- `get_course_work`
- `create_course_work`
- `update_course_work`
- `list_topics`
- `create_topic`
- `list_announcement_summaries`
- `get_announcements`
- `create_announcement`
- `get_course_work_rubric`
- `create_course_work_rubric`
- `get_course_roster`
- `get_guardian_info`
- `search_course_standards`

Catchup does not read the contents of attached files. It returns each file's Google Drive ID and link. To read a file, connect a Google Drive tool to your MCP client as well, such as the Google Drive connector in Claude.

Each install runs in student mode or teacher mode. The mode decides which tools are available and which Google permissions the server requests.

## Development

The project needs Go 1.27.3 or later. It uses the official MCP Go SDK and follows MCP specification `2026-07-28`.

Run the tests:

```bash
go test ./...
```

## License

[Apache-2.0](LICENCE.md)

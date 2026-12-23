# Catchup

Catchup is a local MCP server for Google Classroom. It lets you ask an AI client such as Claude about your classes, and it can post coursework, materials and announcements for you. It can also grade and return student work.

Catchup is in early development and supports teachers only. Support for students will come in a later release.

## Setup

### 1. Create a Google sign-in client

1. Create a project in the [Google Cloud Console](https://console.cloud.google.com) and enable the Google Classroom API.
2. Set up the OAuth consent screen. If the screen stays in testing mode, add your Google account as a test user.
3. Create an OAuth client ID with the application type "Desktop app".
4. Save the client ID and the client secret in a file named `center.json` in the Catchup config folder.

| OS | Path |
|---|---|
| Linux | `~/.config/catchup/center.json` |
| macOS | `~/Library/Application Support/catchup/center.json` |
| Windows | `%AppData%\catchup\center.json` |

```json
{
  "client_id": "your-client-id.apps.googleusercontent.com",
  "client_secret": "your-client-secret"
}
```

### 2. Start the server

```bash
go run ./cmd/catchup-mcp
```

Keep the terminal open. The first time you use a Catchup tool, the server opens your browser so you can sign in to Google.

### 3. Connect Claude Code

Run this command from a second terminal:

```bash
claude mcp add --scope user --transport http catchup http://127.0.0.1:8080/mcp
```

The `--scope user` option makes Catchup available in every folder. Start a new Claude Code session, and then run `claude mcp list` to check that `catchup` is connected.

### Optional settings

You can set these environment variables before you start the server.

| Variable | Purpose |
|---|---|
| `CATCHUP_TIMEZONE` | Your timezone, such as `Asia/Colombo`. The default is the timezone of your computer. |
| `CATCHUP_WEEK_START` | The first day of the week, such as `sunday`. The default is `monday`. |
| `CATCHUP_CENTER_FILE` | A different path for `center.json`. |
| `CATCHUP_DEMO` | Set to `1` to try Catchup with sample classes. This mode needs no Google account. |

## Tools

These tools read your classes:

| Tool | What it does |
|---|---|
| `list_classes` | Lists your classes. |
| `list_topics` | Lists the topics of a class. |
| `list_posts` | Lists the announcements, materials and coursework of a class. It can also list your drafts. |
| `get_post` | Shows the full text and attachments of one post. |
| `list_course_work` | Lists the coursework of a class. |
| `get_course_work` | Shows the details and attachments of one coursework item. |
| `get_course_work_rubric` | Shows the rubric of one coursework item. |
| `list_students` | Lists the students of a class. |
| `list_submissions` | Shows the submissions and grades for one coursework item. |
| `search_resources` | Finds the files and links about a subject. |
| `missing_submissions` | Shows which students have not turned in their work. |

These tools change your classes:

| Tool | What it does |
|---|---|
| `create_course_work` | Creates an assignment or a question. |
| `update_course_work` | Changes coursework or publishes a draft. |
| `create_material` | Creates a material with files or links. |
| `update_material` | Changes a material or publishes a draft. |
| `create_announcement` | Creates an announcement. |
| `update_announcement` | Changes an announcement or publishes a draft. |
| `create_topic` | Adds a topic. |
| `update_topic` | Renames a topic. |
| `create_course_work_rubric` | Adds a rubric to coursework. |
| `update_course_work_rubric` | Replaces the criteria of a rubric. |
| `grade_submission` | Saves a draft grade for one student. Only teachers see it. |
| `return_submission` | Returns the work of one student together with the saved grade. |
| `delete_course_work` | Deletes coursework and its student submissions. |
| `delete_material` | Deletes a material. |
| `delete_announcement` | Deletes an announcement. |
| `delete_course_work_rubric` | Deletes the rubric of coursework. |
| `delete_topic` | Deletes a topic. The posts in the topic stay in the class. |

## Good to know

- New coursework, materials and announcements start as drafts. Students see them only when you ask Catchup to publish them or when you publish them in Classroom.
- Catchup can change and delete only the coursework, materials and announcements that it created. Google does not let it change posts that a teacher made in Classroom.
- Catchup can rename only the topics that it created, but it can delete any topic.
- Similarly, Catchup can grade and return work only for coursework that it created. It can still list the submissions of all coursework.
- A student sees a grade only after you ask Catchup to return the work.
- Catchup can return work only after the student turns it in. For a paper exam that nobody turned in, Catchup can save the draft grades, but you must return the work in Classroom.
- Catchup asks you to sign in to Google again when a new version needs more access.
- Google cannot restore deleted items.
- Rubrics need a Google Workspace for Education Plus license for you and for the class owner.
- Catchup does not read attached files. To read a file, also connect a Google Drive tool such as the Google Drive connector in Claude.
- Changes that you make in Classroom can take up to 5 minutes to show in Catchup.

## Development

Catchup needs Go 1.27.3 or later. Run the tests with this command:

```bash
go test ./...
```

## License

[Apache-2.0](LICENSE)

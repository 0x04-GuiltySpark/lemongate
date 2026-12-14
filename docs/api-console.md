# API Console

Make direct calls to Lemonade's API without writing curl commands. Use it for features that the Web UI does not yet expose—for example, **model aliases in Lemonade 2026.50.10**.

![LemonGate API Console showing a model-list request, its JSON response and the live endpoint reference.](screenshots/api-console.png)

## Send a request

1. Sign in to LemonGate and open the green corner leaf → **API Console**.
2. Choose a preset, or enter a method and API path.
3. Edit the JSON body if needed, then select **Send request**.

The right-hand reference lists the running server's endpoints, parameters and examples. Search it or let it follow your selected request. **Refresh** reloads the reference.

JSON responses show their HTTP status. Audio responses can be played or downloaded.

## Example: create a model alias

An alias gives your clients a stable model name while you change the model behind it.

Choose **Create or update model alias**. It sends `POST /internal/aliases` with a body such as:

```json
{
  "alias": "assistant",
  "target": "MODEL_NAME"
}
```

Replace `MODEL_NAME` with a model name from **List models**, then send. Configure your clients to use `assistant`. To switch models later, submit the same alias with a different target.

Use **List model aliases** to inspect mappings, **Remove model alias** to delete one, or **Alias request schema** for the server's current contract.

## Permissions and limits

Requests use your **browser administrator session**. You do not enter an API key here; LemonGate supplies the server-held admin key. This console therefore does not test a regular API client's permissions.

- Destructive requests ask for confirmation.
- **Cancel** stops waiting; it cannot undo an action already completed.
- Responses are buffered, not streamed. Limits: 1 MiB request, 2 MiB text response, 32 MiB audio/download.
- Closing the console clears responses and audio. Drafts stay only in the current page.

For details beyond the live reference, see [Lemonade's API documentation](https://lemonade-server.ai/docs/api/).

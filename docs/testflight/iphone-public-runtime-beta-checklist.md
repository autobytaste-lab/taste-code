# iPhone Public Runtime TestFlight beta Checklist

For the full deployment walkthrough, see
[`Deploy the TasteCode iOS App to TestFlight`](./deploy-ios-app-to-testflight.md).

## Build Identity

- App display name is `TasteCode`.
- Bundle identifier is set in Xcode to the TasteCode TestFlight app ID.
- Version and build number are incremented before archive.
- Push Notifications capability is enabled for the Runner target.
- APNs key/certificate is configured for the TasteCode push relay.

## Runtime Setup

- On Mac, start the public runtime with `./server.sh --tunnel` through Server Control Terminal handoff.
- Confirm Server Control shows runtime online.
- Confirm Server Control shows a public URL.
- Confirm Server Control shows a fresh pairing code and expiry.

## iPhone Pairing

- Install TestFlight build on a real iPhone.
- Enter the pairing code.
- Confirm app stores a bearer token and uses the public URL when available.
- Confirm `Forget runtime and pair again` recovers from rejected token.

## Core Workspace

- Send a chat prompt and receive streaming assistant text.
- Trigger a permission or ask prompt and approve it from iPhone.
- Browse files read-only.
- Review diffs read-only.
- Open terminal output and confirm it is read-only.
- Open AutoByTaste/GSD status and run safe workflow actions.

## Push Notifications

- Register the device for APNs.
- Trigger approval-needed notification.
- Trigger turn/task-completed notification.
- Trigger failure notification.
- Trigger deployment-live notification if deployment is configured.
- Trigger runtime-disconnected notification.
- Trigger tunnel-unavailable notification.
- Confirm notification payloads contain only event type, identifiers, timestamp, generic message, and target id.
- Tap notification and confirm app fetches details from the paired runtime.

## Recovery

- Expire pairing code and confirm user-facing recovery message.
- Stop the tunnel and confirm reconnect checklist.
- Stop the runtime and confirm offline state.
- Background and resume app during a streamed turn.

# OTT8 live pipeline notes (messy but real)

## what this thing is

i built the pipeline in the same shape from `docs/req.md`, but i did it as code first and then docs, so the writeup is more like system notes after many failed runs, and that means some parts are ugly but they are true to what happened in aws when channels were starting, stopping, and getting stuck between states.

## architecture picture

```mermaid
flowchart LR
    OBS[OBS Studio<br/>SRT caller] -->|srt://ingest_ip:5000| MC[MediaConnect flow<br/>srt-listener]
    MC --> MLI[MediaLive input<br/>MEDIACONNECT]
    MLI --> MLC[MediaLive channel<br/>ABR transcode]
    MLC --> MPG[MediaPackage channel<br/>HLS packaging]
    MPG --> MPE[MediaPackage endpoint<br/>index.m3u8]
    MPE --> CF[CloudFront distribution<br/>CDN cache + CORS]
    CF --> WEB[web/index.html<br/>hls.js player]
    MPE -. origin fallback .-> WEB
```

## part one from req, but mapped to my actual stack

## ingest with srt

ingest is obs to mediaconnect, not a public test feed, because public feeds are random and they die when you need them, so i used `srt-listener` on mediaconnect and obs in caller mode, and the url comes from pipeline output as `obs_url` like `srt://x.x.x.x:5000?mode=caller&latency=120`, which is simple enough and works behind home NAT since obs initiates the connection.

latency is kept at 120 ms on the srt url, which is not ultra low but stable for this assignment.

## transcoding in medialive

the channel template in `configs/channel.json` defines three renditions, 1080p at 6 mbps, 720p at 3 mbps, and 480p at 1.2 mbps, with h264 video and aac audio, and gop size of 2 seconds; framerate and pixel aspect were explicitly set because medialive was rejecting `initializeFromSource` for mediapackage outputs.

One practical thing that bit me: if obs pushes 1440p/50 while channel input spec is hd, pipeline may sit in run state without becoming truly playable, so obs profile/settings matters a lot here, i ended up downscaling to 720p/30 in obs output settings to keep it simple and compatible with channel input spec, and that was a good reminder that source behavior matters a lot for the whole chain (i spent so many hours trying to figure out why the stream was not playing before landing here)

## packaging in mediapackage

mediapackage creates one channel and one hls endpoint, manifest name is `index`, segment duration is 6 seconds, playlist window is 60 seconds, so the endpoint is `.../index.m3u8`; i made apply behavior tolerant to existing resources, so if channel or endpoint already exists, code describes and reuses instead of failing hard.

about manifest structure, what i expect from this endpoint is normal hls multibitrate layout where `index.m3u8` is master playlist and it points to child playlists for each rendition, so in practical terms you should see `#EXTM3U` then multiple `#EXT-X-STREAM-INF` entries (1080p, 720p, 480p with their bandwidth and resolution hints), and each one links to a media playlist that has repeated `#EXTINF:6.0` segment entries with transport stream chunks.

and packaging type here is hls from mediapackage default hls package config (not dash, not cmaf low latency mode), so structure is traditional hls with one master plus variant playlists, which is boring but stable and good enough for assignment scope.

## cdn in cloudfront

cloudfront is created in front of mediapackage endpoint, with short ttl for manifests and longer ttl for segments, and i had to add a managed response headers policy for cors because hls.js fetches manifests over xhr and browser blocks cross origin without `access-control-allow-origin`, so this was not optional, player was failing with code 0 and manifest load errors until this got fixed.

## web player

player is `web/index.html`, no framework, just hls.js and a few buttons for origin/cdn/custom source, and it can take query params from pipeline output, but i changed precedence so query params beat old localstorage value, because stale url in storage was causing false debugging noise where page looked broken while it was just trying an old endpoint.

local server is `cmd/webserver`, and root `/` serves `web/index.html` directly.

## orchestration behavior and why it felt stuck

pipeline orchestration is in `internal/app/pipeline.go`, and there are two modes now because strict waiting is correct but annoying in first run; quick mode returns json fast so you can get obs url and start streaming, strict mode waits for channel running, active input signal, and manifest readiness, which I created to debug broken parts/stages in the chain.

the waiting was feeling stuck because aws is async in almost every step, cloudfront deploy takes time, channel state transitions take time, and delete flows need standby state first, so i added retries and state waits, otherwise cleanup fails with busy or conflict errors even when you did everything right.

## cleanup behavior after failed runs

there is targeted cleanup from `tmp/pipeline-run.json`, and orphan cleanup by prefix, and orphan cleanup is slower because it resolves dependency order and waits for terminal states, but this is way better than leaving multiple channels and flows alive and then not knowing which obs url belongs to which run.

i also fixed a tombstone edge case where channel state is `DELETED` before notfound, old code was waiting only for notfound and looked hung even though aws already considered the channel deleted.

## notes

- main role used for channel creation was `MediaLiveAccessRole`, and missing mediapackage permissions on that role caused output write failures until policy was attached.
- quick run command is `./run.sh run --channel-role-arn <arn>`, strict run is `./run.sh run-strict --channel-role-arn <arn>`.
- final playable link is usually `http://localhost:8000/?cdn=...&origin=...`, and cdn may need a few minutes after distribution creation.
- cleanup path is `./run.sh cleanup` then `./run.sh cleanup-orphans`.

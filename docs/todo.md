## things i did to get ott8 working

1. read aws docs for mediaconnect, medialive, mediapackage, and cloudfront enough to stop making random guesses
2. set up aws env and auth in shell, then tested identity before every run
3. used obs as ingest source (not public srt feed) because public feeds were unstable during testing windows. Also are not guaranted to stay up.
4. created mediaconnect flow with `srt-listener` on port `5000`, obs in caller mode, latency `120ms`
5. connected mediaconnect flow to medialive input (`MEDIACONNECT` input type)
6. built medialive channel template with 3 renditions: 1080p/6mbps, 720p/3mbps, 480p/1.2mbps, h264 + aac, gop 2s
7. created mediapackage channel + hls endpoint (`index.m3u8`) with segment duration `6s` and playlist window `60s`
8. created cloudfront distribution in front of mediapackage, set short ttl for manifests and longer ttl for segments, added cors response headers policy
9. built player page in `web/index.html` with hls.js and controls for origin/cdn/custom source
10. built local web server (`cmd/webserver`) and made root route serve player directly
11. created one-command workflow using `run.sh` (`run`, `run-strict`, `urls`, `serve`, `cleanup`, `cleanup-orphans`)
12. added pipeline orchestration waits/retries for async aws states (channel state, input active, manifest readiness, cloudfront deploy)
13. added cleanup logic for both target run teardown and orphan sweep by prefix
14. documented architecture, operational flow, and conceptual notes in `README.md` and `docs/assignment-walkthrough.md`
15. validated end-to-end playback with obs live -> mediaconnect -> medialive -> mediapackage -> cloudfront -> web player

## learning

- mediaconnect is transport, and if ingest setup is wrong everything after it looks broken even when those services are fine
- srt latency should be set from measured network conditions, not random defaults, and a practical starting rule is around `2x RTT`
- for stable internet, `200-400ms` usually works fine, but for unstable/long distance links it is safer to move to `500ms+` so retransmission has enough time
- going below `120ms` is risky in many real internet paths because recovery window gets too tight, and effective value ends up as the max between sender/receiver settings so both sides should be configured intentionally
- medialive config is picky, especially frame/par/gop fields when output group is mediapackage
- mediapackage part is simple compared to channel wiring, but endpoint/manifest checks still matter a lot
- cloudfront is where browser playback breaks fast if cors and cache behavior are wrong
- services are linked by explicit resource ids/arns (flow arn, input id, channel id, endpoint url), not by magic, so if one id is wrong pipeline can look healthy but carry no real stream. This is a bit different from AWS IVS, where a stream across the whole chain is identified by one stream id.
- cleanup order and state matter, and delete is async, so you can't just call delete in random order and expect clean teardown
- medialive delete behavior can cascade in some paths, one delete can trigger related state changes on attached resources, which is useful but also confusing when debugging. I am still not 100% sure about the exact rules here, but for example deleting channel can trigger input detach and then input delete, and if you try to delete input directly while it's still attached, it will fail with busy error, so you need to wait for detach before delete, but if you delete channel first then it will handle the detach for you, which is a bit more convenient but also less explicit.
- iam role issues can fail very late (for example channel starts but output write fails), so permissions check is part of pipeline check
- stale browser state (old url in local storage or cached manifest) can look like backend failure while aws side is actually fine
- cleanup is not optional in this stack, otherwise next run debugging becomes chaos

this is still a simple chain on paper, but real runs are mostly async state waiting and not-fun retries.

## notes

- I used obs fallback path allowed by assignment note when public srt source is not available
- srt mode choice ended up as `srt-listener` on mediaconnect + caller from obs, which worked reliably for this build.

## sources

- https://docs.aws.amazon.com/mediaconvert/latest/ug/qvbr-guidelines.html
- https://www.mux.com/articles/abr-adaptive-bitrate
- https://docs.aws.amazon.com/medialive/latest/apireference/channels.html
- https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/service/medialive#CreateChannelInput
- https://docs.aws.amazon.com/medialive/latest/ug/creating-channel-template.html

# OTT8 streaming assignment log

This repo is the implementation for the assignment in `docs/req.md`, end to end from OBS srt ingest to web playback through mediaconnect, medialive, mediapackage, and cloudfront.

If you want the long narrative mapping against the assignment asks, check `docs/walkthrough.md`, that file is where I wrote the full flow and my notes in one place. Also check `docs/todo.md` if you enjoy reading.

I used OBS as the SRT source instead of a public SRT feed because I could not land on a reliable SRT public feed during testing; the feeds I tried had availability drops or inconsistent stream behavior (codec/profile/latency), so OBS gave me a stable and repeatable ingest source to validate the whole pipeline.

## Architecture

The path is still simple on paper, obs sends srt to mediaconnect, mediaconnect feeds medialive, medialive pushes abr outputs to mediapackage, cloudfront sits in front, and `web/index.html` pulls hls with hls.js.

```mermaid
flowchart LR
  OBS[OBS Studio<br/>SRT caller] --> MC[MediaConnect<br/>SRT listener]
  MC --> MLI[MediaLive input]
  MLI --> MLC[MediaLive channel<br/>ABR]
  MLC --> MPC[MediaPackage channel]
  MPC --> MPE[MediaPackage endpoint<br/>index.m3u8]
  MPE --> CF[CloudFront CDN]
  CF --> WEB[web/index.html]
  MPE -. origin fallback .-> WEB
```

## Repo shape

I did not over-architect this, `cmd/provision` is still there as low level engine, `internal/aws` wraps all sdk calls, `internal/app` holds services and waits/retries, and `cmd/webserver` serves the player and health endpoint, `configs/channel.json` holds the medialive request template, but operationally I treat `run.sh` as the only interface to the system, so all commands and options are in there, and that is the only file you need to run or debug the pipeline, and it also saves output to `tmp/pipeline-run.json` which is the source of truth for the current run.

## What is implemented

All practical pieces from the assignment are in place (hopefully), ingest over srt, transcode in medialive with 1080p/720p/480p outputs, hls packaging in mediapackage, cloudfront distribution with cors headers for browser playback, plus a small player page and a local server; also there is cleanup logic for both targeted run teardown and orphan sweeps, because failed runs leave resources and then you lose track of which obs url belongs to which channel.

## What you need before first run

You need aws auth working in your shell, plus go, aws cli, and obs installed.

check aws auth first:

```bash
aws sts get-caller-identity
```

you also need one iam role arn for medialive channel/input creation, this is the value you pass as `--channel-role-arn`, and if role does not exist yet you can create it like this:

```bash
cat >/tmp/medialive-trust.json <<'JSON'
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": { "Service": "medialive.amazonaws.com" },
      "Action": "sts:AssumeRole"
    }
  ]
}
JSON

aws iam create-role \
  --role-name MediaLiveAccessRole \
  --assume-role-policy-document file:///tmp/medialive-trust.json
```

then attach permissions, minimal set that worked in this repo was mediaconnect managed ops plus mediapackage access:

```bash
cat >/tmp/medialive-mediaconnect-policy.json <<'JSON'
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "MediaConnectManagedOpsForMediaLive",
      "Effect": "Allow",
      "Action": [
        "mediaconnect:ManagedDescribeFlow",
        "mediaconnect:ManagedAddOutput",
        "mediaconnect:ManagedRemoveOutput",
        "mediaconnect:DescribeFlow"
      ],
      "Resource": "*"
    }
  ]
}
JSON

aws iam put-role-policy \
  --role-name MediaLiveAccessRole \
  --policy-name MediaConnectManagedOps \
  --policy-document file:///tmp/medialive-mediaconnect-policy.json

aws iam attach-role-policy \
  --role-name MediaLiveAccessRole \
  --policy-arn arn:aws:iam::aws:policy/AWSElementalMediaPackageFullAccess
```

get arn:

```bash
aws iam get-role --role-name MediaLiveAccessRole --query 'Role.Arn' --output text
```

## Step by step run

quick mode is what I use most, because it returns run json fast and does not block waiting for input/playback checks.

run:

```bash
./run.sh run --channel-role-arn <MEDIA_LIVE_ROLE_ARN>
```

if you are not using `us-east-1`, pass region explicitly:

```bash
./run.sh run --channel-role-arn <MEDIA_LIVE_ROLE_ARN> --region <AWS_REGION>
```

after run, output is saved to `./tmp/pipeline-run.json`, and that file is the source of truth for this run.

print urls:

```bash
./run.sh urls
```

start obs with `OBS URL` from that output, keep stream key empty, and use stable output profile like 1080p30 + keyframe interval 2 seconds.

start local player server:

```bash
./run.sh serve
```

open the `Open URL` printed by `./run.sh urls`, and in page click `Play Origin` first if cloudfront is still deploying, then `Play CDN` once cdn is ready.

if you want one command that waits for input signal + playback readiness + cloudfront deploy, use strict mode:

```bash
./run.sh run-strict --channel-role-arn <MEDIA_LIVE_ROLE_ARN>
```

## OBS settings that avoid weird failures

obs has to push to the exact `obs_url` from the current run, not from old terminal history, and stream key stays empty for this path; i also keep output at 1080p30 with keyframe 2 seconds, because sending larger source like 1440p50 while channel input spec is hd caused unstable behavior in tests and it wastes time when debugging.

## Cleanup

for normal teardown of one run:

```bash
./run.sh cleanup
```

for leftovers from failed runs:

```bash
./run.sh cleanup-orphans
```

cleanup can feel slow, mostly because cloudfront disable/delete is global and takes time, and medialive/mediaconnect delete paths are async with dependency rules, so code waits and retries instead of failing early and leaving half-deleted state. Took around 10 minutes on my end.

## Known sharp edges

This stack still has some sharp edges, if role permissions are incomplete medialive can run but fail writing to mediapackage, if browser keeps stale src in local storage you can think new run is broken while page is still requesting an old endpoint, and if you run many times without cleanup you may end up with multiple channels named the same thing, then signal checks become confusing fast.

## Final playback evidence (ephemeral)

this is one successful run output i kept as evidence, but this is not a permanently running stream, it depends on obs being live and on leaving aws resources up, so after cleanup or after obs stops these urls can stop working.

```bash
OBS URL:    srt://13.216.102.78:5000?latency=120&mode=caller
Player URL: web/index.html?cdn=https%3A%2F%2Fd3w1srixqq1ojw.cloudfront.net%2Findex.m3u8&origin=https%3A%2F%2F82934cf9c8696bd2.mediapackage.us-east-1.amazonaws.com%2Fout%2Fv1%2F337b9256a4b14e748fa6fb3f05e0d128%2Findex.m3u8
CDN URL:    https://d3w1srixqq1ojw.cloudfront.net/index.m3u8
Open URL:   http://localhost:8000/web/index.html?cdn=https%3A%2F%2Fd3w1srixqq1ojw.cloudfront.net%2Findex.m3u8&origin=https%3A%2F%2F82934cf9c8696bd2.mediapackage.us-east-1.amazonaws.com%2Fout%2Fv1%2F337b9256a4b14e748fa6fb3f05e0d128%2Findex.m3u8&fresh=1&v=1771888833
```

## Playback proof screenshots

player showing active hls playback:

![Streaming proof 1](docs/img/dd2.png)

player/state evidence from another successful run:

![Streaming proof 2](docs/img/dd3.png)

## notes

- long assignment mapping doc is `docs/walkthrough.md`.
- assignment source text is `docs/req.md`.
- quick run is default in `run.sh`, strict run is separate on purpose, and `run.sh` is the only intended interface.
- run output file is project-local `tmp/pipeline-run.json`.
- player page is `web/index.html` and server root `/` points to it.

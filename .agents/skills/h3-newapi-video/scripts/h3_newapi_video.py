#!/usr/bin/env python3
"""经 New API 统一视频入口调用 MiniMax H3（h3-nsfw / h3-nsfw-opt / minimax-h3-flash）。

凭证只从环境变量 NEWAPI_BASE_URL / NEWAPI_VIDEO_KEY 或 --base-url / --api-key 读取，
不落盘、不回显 Authorization 头。
"""

import argparse
import json
import mimetypes
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

LOCAL_MODELS = ("h3-nsfw", "h3-nsfw-opt")
FLASH_MODELS = ("minimax-h3-flash",)
VIDEO_MODELS = LOCAL_MODELS + FLASH_MODELS

CREATE_SIZES = {"480": "480P", "480P": "480P", "768": "768P", "768P": "768P"}
SECOND_SAMPLE_SIZES = ("480P", "720P", "768P", "1080P")
LOCAL_RATIOS = ("16:9", "9:16")
FLASH_RATIOS = ("16:9", "9:16", "21:9", "4:3", "1:1", "3:4", "adaptive")

ASSET_PATH = "/runninghub/v1/h3/assets"
PUBLIC_URL = re.compile(r"^https?://\S+$")
ASSET_NAME = re.compile(r"^(api|openapi)/[A-Za-z0-9_./-]+$")


def get_config(args):
    base = (args.base_url or os.getenv("NEWAPI_BASE_URL", "")).rstrip("/")
    key = args.api_key or os.getenv("NEWAPI_VIDEO_KEY", "")
    if not base or not key:
        raise SystemExit("请设置 NEWAPI_BASE_URL 和 NEWAPI_VIDEO_KEY，或传入 --base-url / --api-key")
    return base, {"Authorization": f"Bearer {key}"}


def call(base, headers, method, path, body=None, timeout=90):
    data = None if body is None else json.dumps(body, ensure_ascii=False).encode()
    request_headers = dict(headers)
    if data is not None:
        request_headers["Content-Type"] = "application/json"
    request = urllib.request.Request(f"{base}{path}", data=data, headers=request_headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as exc:
        raise SystemExit(f"HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')}") from exc
    except urllib.error.URLError as exc:
        raise SystemExit(f"请求失败: {exc.reason}") from exc


def check_seconds(value, low, high):
    if not isinstance(value, int) or isinstance(value, bool):
        raise SystemExit(f"seconds 必须是整数：{value}")
    if not low <= value <= high:
        raise SystemExit(f"seconds 取值范围 {low}–{high}")
    return value


def normalize_size(value):
    size = str(value).strip().upper()
    if size not in CREATE_SIZES:
        raise SystemExit("首采 size 仅支持 480P 或 768P")
    return CREATE_SIZES[size]


def resolve_media(values, limit, name, allow_asset):
    if len(values) > limit:
        raise SystemExit(f"{name} 最多 {limit} 个")
    resolved = []
    for value in values:
        item = value.strip()
        if PUBLIC_URL.match(item) or (allow_asset and ASSET_NAME.match(item)):
            resolved.append(item)
            continue
        hint = "公网 http(s) URL" + ("或 RunningHub 上传返回的 api/… 文件名" if allow_asset else "")
        raise SystemExit(f"{name} 只接受{hint}：{value}")
    return resolved


def resolve_model(args, origin_model=None):
    model = args.model or origin_model
    if not model:
        raise SystemExit("请用 --model 指定模型，或确认原任务响应中带有 model")
    if model not in VIDEO_MODELS:
        raise SystemExit(f"不支持的模型 {model}；可选 {'、'.join(VIDEO_MODELS)}")
    return model


def origin_task(base, headers, task_id, timeout):
    result = call(base, headers, "GET", f"/v1/videos/{urllib.parse.quote(task_id)}", timeout=timeout)
    status = str(result.get("status") or "").lower()
    if status != "succeeded":
        raise SystemExit(f"原任务状态为 {status or 'unknown'}，只有 succeeded 的任务可以续接或二次采样")
    return result


def upload(args, base, headers):
    path = Path(args.file)
    if not path.is_file():
        raise SystemExit(f"文件不存在: {path}")
    boundary = f"----newapi-{uuid.uuid4().hex}"
    content_type = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
    payload = b"".join([
        f"--{boundary}\r\n".encode(),
        f'Content-Disposition: form-data; name="file"; filename="{path.name}"\r\n'.encode(),
        f"Content-Type: {content_type}\r\n\r\n".encode(),
        path.read_bytes(),
        f"\r\n--{boundary}--\r\n".encode(),
    ])
    request = urllib.request.Request(
        f"{base}{ASSET_PATH}", data=payload,
        headers={**headers, "Content-Type": f"multipart/form-data; boundary={boundary}"}, method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=max(args.timeout, 120)) as response:
            print(json.dumps(json.loads(response.read() or b"{}"), ensure_ascii=False, indent=2))
    except urllib.error.HTTPError as exc:
        raise SystemExit(f"HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')}") from exc
    except urllib.error.URLError as exc:
        raise SystemExit(f"请求失败: {exc.reason}") from exc


def create(args, base, headers):
    model = resolve_model(args)
    local = model in LOCAL_MODELS
    body = {"model": model, "prompt": args.prompt}
    if args.seconds is not None:
        body["seconds"] = check_seconds(args.seconds, 4, 15)
    if args.size is not None:
        body["size"] = normalize_size(args.size)
    if args.ratio is not None:
        allowed = LOCAL_RATIOS if local else FLASH_RATIOS
        if args.ratio not in allowed:
            raise SystemExit(f"{model} 的 ratio 仅支持 {'、'.join(allowed)}")
        body["ratio"] = args.ratio
    images = resolve_media(args.image, 9, "image", allow_asset=not local)
    videos = resolve_media(args.video, 3, "video", allow_asset=not local)
    audio = resolve_media(args.audio, 3, "audio", allow_asset=not local)
    if audio and not (images or videos):
        raise SystemExit("参考音频不能作为唯一素材，请同时提供参考图片或参考视频")
    if images:
        body["images"] = images
    if videos or audio:
        body["metadata"] = {}
        if videos:
            body["metadata"]["reference_video"] = videos
        if audio:
            body["metadata"]["reference_audio"] = audio
    if args.no_continuation:
        if not local:
            raise SystemExit("只有 h3-nsfw / h3-nsfw-opt 有续接准备开关")
        body["enable_continuation"] = False
    print(json.dumps(call(base, headers, "POST", "/v1/videos", body, args.timeout), ensure_ascii=False, indent=2))


def continue_task(args, base, headers):
    origin = origin_task(base, headers, args.task_id, args.timeout)
    model = resolve_model(args, origin.get("model"))
    if model not in LOCAL_MODELS:
        raise SystemExit("视频续接仅支持 h3-nsfw / h3-nsfw-opt")
    body = {
        "model": model,
        "prompt": args.prompt,
        "seconds": check_seconds(args.seconds, 4, 30),
        "reference_mode": args.reference_mode,
    }
    images = resolve_media(args.image, 9, "image", allow_asset=False)
    videos = resolve_media(args.video, 3, "video", allow_asset=False)
    audio = resolve_media(args.audio, 3, "audio", allow_asset=False)
    if audio and not (images or videos):
        raise SystemExit("参考音频不能作为唯一素材，请同时提供参考图片或参考视频")
    if images:
        body["images"] = images
    if videos or audio:
        body["metadata"] = {}
        if videos:
            body["metadata"]["reference_video"] = videos
        if audio:
            body["metadata"]["reference_audio"] = audio
    query = urllib.parse.quote(args.task_id)
    print(json.dumps(call(base, headers, "POST", f"/local-h3/v1/videos/{query}/continue", body, args.timeout), ensure_ascii=False, indent=2))


def second_sample(args, base, headers):
    origin = origin_task(base, headers, args.task_id, args.timeout)
    model = resolve_model(args, origin.get("model"))
    if model not in LOCAL_MODELS:
        raise SystemExit("独立二次采样仅支持 h3-nsfw / h3-nsfw-opt")
    body = {"model": model, "size": args.size}
    if args.dit_steps is not None:
        body["dit_steps"] = args.dit_steps
    if args.scale is not None:
        body["scale"] = args.scale
    if args.redraw is not None:
        body["redraw"] = args.redraw
    query = urllib.parse.quote(args.task_id)
    print(json.dumps(call(base, headers, "POST", f"/local-h3/v1/videos/{query}/second-sampling", body, args.timeout), ensure_ascii=False, indent=2))


def run_task(args, base, headers):
    task_id = urllib.parse.quote(args.task_id)
    if args.command == "query":
        print(json.dumps(call(base, headers, "GET", f"/v1/videos/{task_id}", timeout=args.timeout), ensure_ascii=False, indent=2))
        return
    if args.command == "cancel":
        origin = call(base, headers, "GET", f"/v1/videos/{task_id}", timeout=args.timeout)
        model = origin.get("model")
        if model and model not in LOCAL_MODELS:
            raise SystemExit("取消仅支持 h3-nsfw / h3-nsfw-opt 的排队中或生成中任务")
        print(json.dumps(call(base, headers, "DELETE", f"/v1/videos/{task_id}", timeout=args.timeout), ensure_ascii=False, indent=2))
        return
    if args.command == "download":
        request = urllib.request.Request(f"{base}/v1/videos/{task_id}/content", headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=max(args.timeout, 300)) as response:
                Path(args.output).write_bytes(response.read())
        except urllib.error.HTTPError as exc:
            raise SystemExit(f"HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')}") from exc
        print(args.output)
        return
    deadline = time.monotonic() + args.wait_timeout
    while True:
        result = call(base, headers, "GET", f"/v1/videos/{task_id}", timeout=args.timeout)
        print(json.dumps(result, ensure_ascii=False))
        sys.stdout.flush()
        status = str(result.get("status") or "").lower()
        if status == "succeeded":
            return 0
        if status in {"failed", "cancelled", "expired"}:
            return 1
        if time.monotonic() >= deadline:
            print(f"等待超时，最后状态 {status or 'unknown'}", file=sys.stderr)
            return 1
        time.sleep(args.interval)


def make_parser():
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument("--base-url", help="网关根地址，默认取 NEWAPI_BASE_URL")
    common.add_argument("--api-key", help="网关令牌，默认取 NEWAPI_VIDEO_KEY")
    common.add_argument("--timeout", type=int, default=90)

    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)

    create_parser = commands.add_parser("create", parents=[common], help="提交视频任务 POST /v1/videos")
    create_parser.add_argument("--prompt", required=True)
    create_parser.add_argument("--model", choices=VIDEO_MODELS, default="h3-nsfw")
    create_parser.add_argument("--seconds", type=int, help="4–15 秒；省略时本地 H3 默认 10、RunningHub 默认 5")
    create_parser.add_argument("--size", help="480P 或 768P")
    create_parser.add_argument("--ratio", help="本地 H3：16:9 / 9:16；Flash 另支持 adaptive、21:9、4:3、1:1、3:4")
    create_parser.add_argument("--image", action="append", default=[], metavar="URL", help="参考图片，最多 9 个")
    create_parser.add_argument("--video", action="append", default=[], metavar="URL", help="参考视频，最多 3 个")
    create_parser.add_argument("--audio", action="append", default=[], metavar="URL", help="参考音频，最多 3 个，不能单独使用")
    create_parser.add_argument("--no-continuation", action="store_true", help="首段不保存续接数据（仅本地 H3）")

    for name in ("query", "wait", "cancel", "download"):
        item = commands.add_parser(name, parents=[common])
        item.add_argument("task_id", help="网关返回的任务 ID")
        if name == "wait":
            item.add_argument("--interval", type=int, default=5)
            item.add_argument("--wait-timeout", type=int, default=900, help="等待上限秒数，默认 900")
        if name == "download":
            item.add_argument("--output", required=True)

    continue_parser = commands.add_parser("continue", parents=[common], help="视频续接，创建新任务 ID")
    continue_parser.add_argument("task_id", help="首段/上一段成功的任务 ID")
    continue_parser.add_argument("--prompt", required=True)
    continue_parser.add_argument("--seconds", type=int, required=True, help="本段时长 4–30 秒")
    continue_parser.add_argument("--model", choices=VIDEO_MODELS, help="省略时读取原任务的 model")
    continue_parser.add_argument("--reference-mode", choices=["inherit", "append", "replace"], default="inherit")
    continue_parser.add_argument("--image", action="append", default=[], metavar="URL")
    continue_parser.add_argument("--video", action="append", default=[], metavar="URL")
    continue_parser.add_argument("--audio", action="append", default=[], metavar="URL")

    second_parser = commands.add_parser("second-sample", parents=[common], help="独立二次采样，创建新任务 ID")
    second_parser.add_argument("task_id", help="首采成功的任务 ID")
    second_parser.add_argument("--model", choices=VIDEO_MODELS, help="省略时读取原任务的 model")
    second_parser.add_argument("--size", choices=SECOND_SAMPLE_SIZES, default="768P")
    second_parser.add_argument("--dit-steps", type=int, choices=range(1, 9))
    second_parser.add_argument("--scale", type=float)
    second_parser.add_argument("--redraw", choices=["保真", "标准"])

    upload_parser = commands.add_parser("upload", parents=[common], help="上传 RunningHub 素材 POST /runninghub/v1/h3/assets")
    upload_parser.add_argument("file", help="本地文件，返回 fileName 可放入 images / metadata.*")

    return parser


def main():
    args = make_parser().parse_args()
    base, headers = get_config(args)
    if args.command == "upload":
        return upload(args, base, headers)
    if args.command == "create":
        return create(args, base, headers)
    if args.command == "continue":
        return continue_task(args, base, headers)
    if args.command == "second-sample":
        return second_sample(args, base, headers)
    return run_task(args, base, headers)


if __name__ == "__main__":
    sys.exit(main() or 0)

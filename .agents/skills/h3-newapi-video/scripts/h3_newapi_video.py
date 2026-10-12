#!/usr/bin/env python3
"""经 New API 统一视频入口调用 MiniMax-H3。凭证只从环境变量读取。"""

import argparse
import json
import mimetypes
import os
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

VIDEO_MODELS = (
    "MiniMax-H3",
    "minimax-h3-ultra",
    "h3-goldfish",
    "h3-singularity",
    "h3-qwen-nfsw-10eros",
    "h3-qwen-nfsw-fused",
    "h3-fused",
    "h3-10eros",
    "h3-singularity-quality",
    "h3-singularity-fast",
    "h3-test-model",
    "h3-singularity-combat",
    "h3-singularity-dualpass",
    "h3-goldfish-dualpass",
)
REF2VA_ONLY_MODELS = set(VIDEO_MODELS) - {"MiniMax-H3", "minimax-h3-ultra"}
DUALPASS_MODELS = {"h3-singularity-dualpass", "h3-goldfish-dualpass"}
CONTINUATION_MODELS = {"MiniMax-H3", "h3-goldfish", "h3-singularity", "minimax-h3-ultra"}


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


def parse_media(value):
    try:
        role, url = value.split("=", 1)
    except ValueError as exc:
        raise argparse.ArgumentTypeError("媒体格式为 role=url") from exc
    if role in {"first_frame", "last_frame", "reference_image"}:
        return {"type": "image_url", "image_url": {"url": url}, "role": role}
    if role == "reference_video":
        return {"type": "video_url", "video_url": {"url": url}, "role": role}
    if role == "reference_audio":
        return {"type": "audio_url", "audio_url": {"url": url}, "role": role}
    raise argparse.ArgumentTypeError("role 仅支持 first_frame、last_frame、reference_image、reference_video、reference_audio")


def reject_local_refs(url):
    lowered = url.strip().lower()
    for prefix in ("mm_file://", "asset://", "file-"):
        if lowered.startswith(prefix):
            raise SystemExit(f"网关不接受 {url}，请先 upload 再用 file-url 返回的 url")
    if lowered.startswith("file_"):
        raise SystemExit(f"网关不接受文件 ID {url}，请先 file-url 查询再用返回的 url")


def upload(args, base, headers):
    path = Path(args.file)
    if not path.is_file():
        raise SystemExit(f"文件不存在: {path}")
    boundary = f"----newapi-{uuid.uuid4().hex}"
    content_type = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
    parts = [
        f"--{boundary}\r\n".encode(),
        f'Content-Disposition: form-data; name="file"; filename="{path.name}"\r\n'.encode(),
        f"Content-Type: {content_type}\r\n\r\n".encode(),
        path.read_bytes(),
        f"\r\n--{boundary}\r\n".encode(),
        b'Content-Disposition: form-data; name="purpose"\r\n\r\nvision\r\n',
        f"--{boundary}--\r\n".encode(),
    ]
    request = urllib.request.Request(
        f"{base}/v1/files", data=b"".join(parts),
        headers={**headers, "Content-Type": f"multipart/form-data; boundary={boundary}"}, method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=args.timeout) as response:
            print(response.read().decode("utf-8", "replace"))
    except urllib.error.HTTPError as exc:
        raise SystemExit(f"HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')}") from exc


def create(args, base, headers):
    media = [parse_media(item) for item in args.media]
    for item in media:
        for key in ("image_url", "video_url", "audio_url"):
            if key in item:
                reject_local_refs(item[key]["url"])
    has_frames = any(item["role"] in {"first_frame", "last_frame"} for item in media)
    has_references = any(item["role"].startswith("reference_") for item in media)
    has_visual_reference = any(item["role"] in {"reference_image", "reference_video"} for item in media)
    if args.turbo_lora is not None and args.model != "minimax-h3-ultra":
        raise SystemExit("--turbo-lora 仅支持 minimax-h3-ultra")
    if args.base_model == "10eros" and args.turbo_lora not in (None, "default"):
        raise SystemExit("10eros 仅支持专属 Turbo，请省略 --turbo-lora 或使用 default")
    if args.base_model and args.model != "minimax-h3-ultra":
        raise SystemExit("--base-model 仅支持 minimax-h3-ultra")
    if args.model == "minimax-h3-ultra":
        if not (has_frames or has_visual_reference):
            raise SystemExit("Ultra 需要首尾帧或图片/视频参考")
        if args.base_model == "singularity" and (has_frames or not has_visual_reference):
            raise SystemExit("Ultra 的 singularity 底模仅支持多参考")
        if args.speed_mode not in (None, "fast") or args.turbo or args.lora_preset != "none" or args.lora_strength is not None:
            raise SystemExit("Ultra 仅支持默认或 fast；Turbo 与 LoRA 由服务端配置")
    if args.model in REF2VA_ONLY_MODELS and not has_visual_reference:
        raise SystemExit(f"{args.model} 仅支持 Ref2VA；请提供 reference_image 或 reference_video")
    if args.ratio == "adaptive" and not media:
        raise SystemExit("文生视频不能使用 --ratio adaptive")
    if has_frames and (args.ratio != "adaptive" or has_references):
        raise SystemExit("首尾帧必须使用 adaptive，且不能与参考素材混用")
    if args.enable_continuation:
        if args.model not in CONTINUATION_MODELS:
            raise SystemExit("网关续接支持 MiniMax-H3、h3-goldfish、h3-singularity；Ultra 需目标网关已开放")
        if not any(item["role"] in {"reference_image", "reference_video"} for item in media):
            raise SystemExit("--enable-continuation 需要参考图片或参考视频")
    steps = args.steps
    if args.speed_mode:
        if args.model not in {"MiniMax-H3", "h3-goldfish", "h3-singularity", "minimax-h3-ultra"}:
            raise SystemExit("--speed-mode 支持 MiniMax-H3、h3-goldfish、h3-singularity；Ultra 只支持 fast")
        if args.turbo:
            raise SystemExit("--speed-mode 不能与 --turbo 同时使用")
        if args.model == "h3-singularity":
            if steps is not None and steps != 8:
                raise SystemExit("奇异三档首采固定 8 步；请省略 --steps 或传 --steps 8")
            steps = 8
    if args.model in DUALPASS_MODELS:
        if args.speed_mode or args.turbo or args.enable_continuation or args.lora_preset != "none" or args.lora_strength is not None:
            raise SystemExit(f"{args.model} 使用固定双采工作流，不支持速度档、Turbo、续接或额外 LoRA")
        if steps is not None and steps != 8:
            raise SystemExit(f"{args.model} 固定首采 8 步、二采 4 步")
        steps = 8
    if args.model == "h3-test-model":
        if args.speed_mode or args.turbo or args.enable_continuation or args.lora_preset != "none" or args.lora_strength is not None:
            raise SystemExit("h3-test-model 使用固定工作流，不支持速度档、Turbo、网关续接或额外 LoRA")
        if steps is not None and steps != 12:
            raise SystemExit("h3-test-model 固定 12 步；请省略 --steps 或传 --steps 12")
        steps = 12
    if args.model in {"h3-singularity-quality", "h3-singularity-fast", "h3-singularity-combat"}:
        if not has_visual_reference:
            raise SystemExit(f"{args.model} 仅支持 Ref2VA；请提供 reference_image 或 reference_video")
        if has_frames:
            raise SystemExit(f"{args.model} 不支持首帧或尾帧，请改用参考素材")
        if args.turbo:
            raise SystemExit(f"{args.model} 已内置固定加速配置，不能使用 --turbo")
    if args.model in {"h3-singularity-quality", "h3-singularity-combat"}:
        if steps is None:
            steps = 20
        if not 1 <= steps <= 50:
            raise SystemExit(f"{args.model} 的 --steps 必须在 1～50")
    if args.model == "h3-singularity-fast":
        if steps is not None and steps != 8:
            raise SystemExit("h3-singularity-fast 固定 8 步；请省略 --steps 或传 --steps 8")
        steps = 8
    if args.model == "h3-goldfish":
        if args.turbo:
            raise SystemExit("h3-goldfish 固定使用 8 步，不能使用 --turbo")
        if args.speed_mode is None:
            steps = 8
    if args.turbo and steps is None:
        steps = 4
    if args.turbo and steps != 4:
        raise SystemExit("网关 turbo=true 时步数必须为 4")
    body = {
        "model": args.model,
        "content": [{"type": "text", "text": args.prompt}, *media],
        "resolution": args.resolution,
        "duration": args.duration,
        "ratio": args.ratio,
    }
    if args.speed_mode:
        body["speed_mode"] = args.speed_mode
    if args.turbo_lora is not None:
        body["turbo_lora"] = args.turbo_lora
    if args.base_model is not None:
        body["base_model"] = args.base_model
    if steps is not None:
        body["num_inference_steps"] = steps
    if args.turbo:
        body["turbo"] = True
    if args.lora_preset != "none":
        body["lora_preset"] = args.lora_preset
    if args.lora_strength is not None:
        body["lora_strength"] = args.lora_strength
    if args.enable_continuation:
        body["enable_continuation"] = True
    print(json.dumps(call(base, headers, "POST", "/v1/videos", body, args.timeout), ensure_ascii=False, indent=2))


def run_task(args, base, headers):
    task_id = urllib.parse.quote(args.task_id)
    if args.command == "query":
        result = call(base, headers, "GET", f"/v1/videos/{task_id}", timeout=args.timeout)
    elif args.command == "cancel":
        result = call(base, headers, "DELETE", f"/v1/videos/{task_id}", timeout=args.timeout)
    elif args.command == "file-url":
        result = call(base, headers, "GET", f"/v1/files/{task_id}", timeout=args.timeout)
    elif args.command == "second-sample":
        body = {"target_resolution": args.target_resolution, "dit_steps": args.dit_steps, "scale": args.scale, "redraw": args.redraw}
        result = call(base, headers, "POST", f"/v1/videos/{task_id}/second-sampling", body, args.timeout)
    elif args.command == "continue":
        media = [parse_media(item) for item in args.media]
        if any(item["role"] in {"first_frame", "last_frame"} for item in media):
            raise SystemExit("视频续接只接受参考素材，不能使用首帧或尾帧")
        for item in media:
            for key in ("image_url", "video_url", "audio_url"):
                if key in item:
                    reject_local_refs(item[key]["url"])
        body = {
            "content": [{"type": "text", "text": args.prompt}, *media],
            "duration": args.duration,
            "reference_mode": args.reference_mode,
        }
        if args.steps is not None:
            body["num_inference_steps"] = args.steps
        result = call(base, headers, "POST", f"/v1/videos/{task_id}/continue", body, args.timeout)
    elif args.command == "download":
        request = urllib.request.Request(f"{base}/v1/videos/{task_id}/content", headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=args.timeout) as response:
                Path(args.output).write_bytes(response.read())
        except urllib.error.HTTPError as exc:
            raise SystemExit(f"HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')}") from exc
        print(args.output)
        return
    else:
        deadline = time.monotonic() + args.wait_timeout
        while True:
            result = call(base, headers, "GET", f"/v1/videos/{task_id}", timeout=args.timeout)
            print(json.dumps(result, ensure_ascii=False))
            status = str(result.get("status") or "").lower()
            if status in {"succeeded", "failed", "cancelled", "expired"} or time.monotonic() >= deadline:
                return
            time.sleep(args.interval)
    print(json.dumps(result, ensure_ascii=False, indent=2))


def make_parser():
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument("--base-url")
    common.add_argument("--api-key")
    common.add_argument("--timeout", type=int, default=90)
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    upload_parser = commands.add_parser("upload", parents=[common], help="上传素材到网关 /v1/files")
    upload_parser.add_argument("file")
    file_url_parser = commands.add_parser("file-url", parents=[common], help="查询文件 url")
    file_url_parser.add_argument("task_id", help="file_* ID")
    create_parser = commands.add_parser("create", parents=[common])
    create_parser.add_argument("--prompt", required=True)
    create_parser.add_argument("--model", choices=VIDEO_MODELS, default="MiniMax-H3")
    create_parser.add_argument("--base-model", choices=["hybrid", "singularity", "10eros"])
    create_parser.add_argument("--turbo-lora", choices=["default", "lightx2v_8step", "lightx2v_4step"])
    create_parser.add_argument("--resolution", choices=["384P", "480P", "576P", "720P", "768P", "1080P", "2K"], default="480P")
    create_parser.add_argument("--duration", type=int, choices=range(4, 31), default=6)
    create_parser.add_argument("--ratio", default="16:9")
    create_parser.add_argument("--steps", type=int, default=None)
    create_parser.add_argument("--speed-mode", choices=["full", "normal", "fast"])
    create_parser.add_argument("--turbo", action="store_true")
    create_parser.add_argument("--lora-preset", choices=["none", "momo_face", "aftermidnight", "hearmeman_hmcumshot"], default="none")
    create_parser.add_argument("--lora-strength", type=float)
    create_parser.add_argument("--media", action="append", default=[], metavar="ROLE=URL")
    create_parser.add_argument("--enable-continuation", action="store_true", help="保存运动上下文以便成功后续接；支持 MiniMax-H3、h3-goldfish、h3-singularity")
    list_parser = commands.add_parser("list", parents=[common], help="查询当前 API key 的任务列表")
    list_parser.add_argument("--status", default=None, help="按状态筛选，如 queued/processing/succeeded/failed")
    list_parser.add_argument("--page", type=int, default=1)
    list_parser.add_argument("--size", type=int, default=20)
    list_parser.add_argument("--platform", default=None)
    list_parser.add_argument("--action", default=None)
    for name in ("query", "cancel", "wait", "download", "continue", "second-sample", "file-url", "list"):
        if name in {"file-url", "list"}:
            continue
        item = commands.add_parser(name, parents=[common])
        item.add_argument("task_id", help="网关公开任务 ID")
        if name == "wait":
            item.add_argument("--interval", type=int, default=5)
            item.add_argument("--wait-timeout", type=int, default=900)
        if name == "download":
            item.add_argument("--output", required=True)
        if name == "second-sample":
            item.add_argument("--target-resolution", choices=["480P", "768P", "1080P", "2K"], default="768P")
            item.add_argument("--dit-steps", type=int, choices=range(1, 9), default=4)
            item.add_argument("--scale", type=float, choices=[v / 10 for v in range(10, 41)], default=2.0)
            item.add_argument("--redraw", default="保真")
        if name == "continue":
            item.add_argument("--prompt", required=True)
            item.add_argument("--duration", type=int, choices=range(4, 31), required=True)
            item.add_argument("--reference-mode", choices=["inherit", "append", "replace"], default="inherit")
            item.add_argument("--steps", type=int, choices=range(1, 51))
            item.add_argument("--media", action="append", default=[], metavar="ROLE=URL")
    return parser




def run_task_list(args, base, headers):
    params = []
    if args.status:
        params.append(('status', args.status))
    if args.platform:
        params.append(('platform', args.platform))
    if args.action:
        params.append(('action', args.action))
    params.append(('page', str(args.page)))
    params.append(('size', str(args.size)))
    qs = urllib.parse.urlencode(params)
    print(json.dumps(call(base, headers, 'GET', f'/api/task/token?{qs}', timeout=args.timeout), ensure_ascii=False, indent=2))

if __name__ == "__main__":
    arguments = make_parser().parse_args()
    if arguments.command == "list":
        api_base, auth_headers = get_config(arguments)
        run_task_list(arguments, api_base, auth_headers)
    else:
        api_base, auth_headers = get_config(arguments)
        if arguments.command == "upload":
            upload(arguments, api_base, auth_headers)
        elif arguments.command == "create":
            create(arguments, api_base, auth_headers)
        else:
            run_task(arguments, api_base, auth_headers)

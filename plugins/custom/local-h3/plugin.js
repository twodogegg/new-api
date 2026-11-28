const WORKFLOWS = {
  "h3-eros": {images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: true},
  "h3": {images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: true},
  "h3-opt": {images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: true},
  "h3-nsfw": {images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: true},
  "h3-nsfw-opt": {images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: true},
};
const ASPECT_RATIOS = {
  "9:16": "9:16 (Portrait Widescreen)",
  "16:9": "16:9 (Widescreen)",
};
// Limits mirror the H3 server's own /v1/files validation so an oversized or
// unsupported file is rejected before it is streamed across the network.
const ASSET_LIMITS = { image: 30, video: 50, audio: 15 };
const UPLOAD_SUFFIXES = {
  image: [".jpg", ".jpeg", ".png", ".webp"],
  video: [".mp4", ".mov", ".webm", ".mkv"],
  audio: [".wav", ".mp3", ".flac", ".m4a", ".ogg", ".aac"],
};

export const meta = {
  apiVersion: 1,
  key: "local-h3",
  name: "Local MiniMax H3",
  icon: "text:H3",
  version: "1.10.1",
  author: { name: "new-api" },
  description: { en: "MiniMax H3 video generation", zh: "生成 MiniMax H3 视频" },

  models: Object.keys(WORKFLOWS),
  fetchMode: "per_task",
  auth: "api_key",
  upstreams: ["vendor", "new_api"],
  // The H3 worker downloads public reference URLs itself, which is slow when
  // its outbound network is poor. This upload route streams a client file
  // straight to the worker's /v1/files so references never leave the link
  // between the gateway and the worker.
  routes: [{ method: "POST", path: "/local-h3/v1/files", type: "submit", bodyTypes: ["multipart"], decode: "upload", render: "uploaded" }],
  protocols: ["openai_video"],
  usageSchema: {
    seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
  },
  usageProfiles: [{
    models: ["h3-nsfw", "h3-nsfw-opt"],
    schema: {
      seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
      resolution: { enum: ["480", "768", "1080"], description: { en: "Output video resolution", zh: "输出视频分辨率" } },
    },
    examples: [
      { label: "480P", facts: { seconds: 5, resolution: "480" } },
      { label: "768P", facts: { seconds: 5, resolution: "768" } },
    ],
  }],
};

function numberField(value, fallback, name, min, max) {
  const number = value === undefined ? fallback : typeof value === "number" || typeof value === "string" ? Number(value) : NaN;
  if (!Number.isFinite(number) || number < min || number > max) throw new Error(name + " is outside the supported range");
  return number;
}

function isAssetID(value) {
  return typeof value === "string" && /^task_[A-Za-z0-9]{1,64}$/.test(value);
}

function assetCredential(ctx) {
  return utils.hmacSHA256(ctx.baseUrl.replace(/\/+$/, ""), ctx.apiKey);
}

// A reference is either a public http(s) URL the worker fetches itself or the
// gateway task ID of a successful upload on this plugin. Uploaded files are
// resolved to mm_file:// handles so the worker reads them from its own input
// directory instead of the public network.
function resolveAsset(ctx, value, kind) {
  if (!isAssetID(value)) return value;
  const asset = (ctx.originTasks || []).find(function (task) { return task.taskId === value; });
  if (!asset || asset.status !== "SUCCESS" || asset.action !== "file_upload" || !asset.data || asset.data.kind !== kind)
    throw new Error("Reference must be a successful H3 " + kind + " upload");
  if (asset.data.credential !== assetCredential(ctx))
    throw new Error("H3 upload belongs to another channel; upload the file again");
  return "mm_file://" + asset.data.fileId;
}

// Reference media is a public http(s) URL or an uploaded asset ID. Callers can
// either let the vendor download a URL or upload once through the plugin's
// /local-h3/v1/files route and pass the returned ID here.
function mediaURLs(value, max, name) {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > max) throw new Error(name + " must be an array with at most " + max + " URLs");
  return value.map(function (url) {
    if (typeof url !== "string") throw new Error(name + " must contain public http(s) URLs or uploaded file IDs");
    const trimmed = url.trim();
    if (trimmed.length > 2048 || (!/^https?:\/\/\S+$/.test(trimmed) && !isAssetID(trimmed)))
      throw new Error(name + " must contain public http(s) URLs or uploaded file IDs");
    return trimmed;
  });
}

// H3 native clients send the prompt and media inside a `content` array with
// `duration` and `ratio`. Only reference roles map onto these workflows; frame
// roles would silently become references, so they are rejected by name.
function nativeContent(content) {
  if (!Array.isArray(content) || content.length === 0) throw new Error("content must be a non-empty array");
  const texts = [];
  const images = [];
  const audios = [];
  const videos = [];
  for (const item of content) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("content items must be objects");
    const role = item.role === undefined ? "" : item.role;
    if (typeof role !== "string") throw new Error("content role must be a string");
    if (item.type === "text") {
      if (typeof item.text !== "string" || !item.text.trim()) throw new Error("content text must not be empty");
      texts.push(item.text);
      continue;
    }
    let field;
    let expectedRole;
    let urls;
    if (item.type === "image_url") {
      field = "image_url";
      expectedRole = "reference_image";
      urls = images;
    } else if (item.type === "video_url") {
      field = "video_url";
      expectedRole = "reference_video";
      urls = videos;
    } else if (item.type === "audio_url") {
      field = "audio_url";
      expectedRole = "reference_audio";
      urls = audios;
    } else {
      throw new Error("Unsupported content type: " + String(item.type));
    }
    if (role !== "" && role !== expectedRole) throw new Error("content " + item.type + " role must be " + expectedRole);
    const media = item[field];
    if (!media || typeof media !== "object" || typeof media.url !== "string") throw new Error("content " + item.type + " must contain url");
    urls.push(media.url);
  }
  return { prompt: texts.join("\n"), images: images, audios: audios, videos: videos };
}

// Accept both the workflow preset ("480"/"768") and the H3 native unit suffix
// ("480P"/"768P"). The unified document also calls this "size". Graph workflows
// additionally accept 1080P.
function videoResolution(value, allow1080) {
  const resolution = typeof value === "string" ? value.trim().replace(/[Pp]$/, "") : value;
  if (!["480", "768"].includes(resolution) && !(allow1080 && resolution === "1080")) {
    if (resolution === "1080") throw new Error("resolution 1080P is not supported by these workflows; use 480P or 768P");
    throw new Error("resolution must be 480 or 768");
  }
  return resolution;
}

// The unified document carries reference media and frame hints under
// `metadata`, uses `size` for resolution and `images` for reference images.
// These workflows only run reference media (no first/last-frame nodes), so
// frame hints are rejected by name instead of being silently dropped.
function documentMetadata(body) {
  const metadata = body.metadata;
  if (metadata === undefined) return {};
  if (!metadata || typeof metadata !== "object" || Array.isArray(metadata)) throw new Error("metadata must be an object");
  if (metadata.first_frame_image !== undefined || metadata.last_frame_image !== undefined)
    throw new Error("first and last frame images are not supported by these workflows; use reference images, video, or audio");
  for (const key of Object.keys(metadata)) {
    if (!["reference_video", "reference_audio"].includes(key)) throw new Error("Unsupported H3 metadata field: " + key);
  }
  return metadata;
}

function videoRequest(body, model) {
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  const modelName = model || body.model || "minimax-h3-standard";
  if (!Object.hasOwn(WORKFLOWS, modelName)) throw new Error("Unsupported H3 model");
  const workflow = WORKFLOWS[modelName];
  const fields = ["enable_continuation", "model", "prompt", "seconds", "duration", "resolution", "aspect_ratio", "ratio", "content", "reference_images", "reference_audio", "reference_video", "size", "images", "metadata"];
  if (workflow.v2) {
    fields.push("reference_videos");
  }
  for (const key of Object.keys(body)) {
    if (!fields.includes(key)) throw new Error("Unsupported H3 field: " + key);
  }
  // Unified-document aliases: size -> resolution, images -> reference_images,
  // metadata.reference_video/reference_audio -> reference fields. Same-meaning
  // fields must not be mixed across the two styles.
  const metadata = documentMetadata(body);
  if (body.size !== undefined && body.resolution !== undefined) throw new Error("Use size or resolution, not both");
  if (body.images !== undefined && body.reference_images !== undefined) throw new Error("Use images or reference_images, not both");
  if (metadata.reference_video !== undefined && body.reference_video !== undefined) throw new Error("Use metadata.reference_video or reference_video, not both");
  if (metadata.reference_audio !== undefined && body.reference_audio !== undefined) throw new Error("Use metadata.reference_audio or reference_audio, not both");
  const content = body.content === undefined ? null : nativeContent(body.content);
  if (content) {
    for (const key of ["reference_images", "images", "reference_audio", "reference_video", "reference_videos", "metadata"]) {
      if (body[key] !== undefined) throw new Error("Use content or " + key + ", not both");
    }
    if (content.prompt && body.prompt !== undefined && String(body.prompt).trim() !== content.prompt.trim())
      throw new Error("Use prompt or content text, not both");
    if (!workflow.v2 && content.videos.length > 1) throw new Error("This model accepts one reference video");
  }
  const prompt = content && content.prompt ? content.prompt : body.prompt;
  if (typeof prompt !== "string" || !prompt.trim()) throw new Error("prompt is required");
  // Both workflows support 4–15 seconds; validate before usage reservation.
  if (body.seconds !== undefined && body.duration !== undefined && Number(body.seconds) !== Number(body.duration))
    throw new Error("Use seconds or duration, not both");
  const seconds = numberField(body.seconds === undefined ? body.duration : body.seconds, 10, "seconds", 4, 15);
  if (!Number.isInteger(seconds)) throw new Error("seconds must be an integer");
  if (body.aspect_ratio !== undefined && body.ratio !== undefined && body.aspect_ratio !== body.ratio)
    throw new Error("Use aspect_ratio or ratio, not both");
  const aspectRatio = body.aspect_ratio !== undefined ? body.aspect_ratio : body.ratio === undefined ? workflow.aspectRatio : body.ratio;
  if (typeof aspectRatio !== "string" || !Object.hasOwn(ASPECT_RATIOS, aspectRatio)) throw new Error("aspect_ratio must be 16:9 or 9:16");
  // Flat reference_video is a single URL; metadata.reference_video is an array.
  // Normalize both into one list while enforcing each workflow's video limit.
  const videoList = metadata.reference_video !== undefined
    ? mediaURLs(metadata.reference_video, workflow.videos.length, "metadata.reference_video")
    : body.reference_video === undefined || body.reference_video === ""
      ? []
      : mediaURLs([body.reference_video], 1, "reference_video");
  const referenceImages = content ? content.images : body.images !== undefined ? body.images : body.reference_images;
  const referenceAudio = content ? content.audios : body.reference_audio !== undefined ? body.reference_audio : metadata.reference_audio;
  const request = {
    model: modelName,
    enable_continuation: body.enable_continuation !== false,
    prompt: prompt,
    seconds: seconds,
    resolution: modelName === "minimax-h3-flash" ? "480" : videoResolution(body.resolution === undefined ? body.size === undefined ? workflow.resolution : body.size : body.resolution, workflow.graph),
    aspect_ratio: aspectRatio,
    reference_images: mediaURLs(referenceImages, workflow.images.length, "reference_images"),
    reference_audio: mediaURLs(referenceAudio, 3, "reference_audio"),
    // Clear unused nodes so the workflow's example images cannot leak into
    // a caller's generation. RunningHub uses None for optional media inputs.
    reference_video: videoList[0] || "",
  };
  if (!workflow.v2) {
    if (content && content.videos.length) request.reference_video = mediaURLs(content.videos, 1, "reference_video")[0];
    return request;
  }
  if (videoList.length && body.reference_videos !== undefined) throw new Error("Use reference_video or reference_videos, not both");
  request.reference_videos = content && content.videos.length
    ? mediaURLs(content.videos, 3, "reference_videos")
    : mediaURLs(body.reference_videos === undefined ? videoList : body.reference_videos, 3, "reference_videos");
  delete request.reference_video;
  return request;
}

export function buildSubmitRequest(ctx) {
  const root = ctx.baseUrl.replace(/\/+$/, "");
  const req = ctx.requestBody || {};
  if (ctx.action === "file_upload") {
    if (typeof req.fileRef !== "string" || !req.fileRef) throw new Error("Upload file is missing");
    return {
      url: root + (ctx.upstream && ctx.upstream.kind === "new_api" ? "/local-h3/v1/files" : "/v1/files"),
      method: "POST",
      headers: { Authorization: "Bearer " + ctx.apiKey },
      bodyType: "multipart",
      parts: [{ name: "file", fileRef: req.fileRef, filename: req.filename }],
    };
  }
  const headers = { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey };
  if (ctx.action === "continuation" || ctx.action === "secondSampling") {
    if (!ctx.originTaskId) throw new Error("origin task is required");
    const body = Object.assign({}, req);
    delete body.model;
    const suffix = ctx.action === "continuation" ? "continue" : "second-sampling";
    return {url: root + "/v2/video_generation/" + encodeURIComponent(ctx.originTaskId) + "/" + suffix, method: "POST", headers, body};
  }
  const request = videoRequest(req, ctx.upstreamModel || ctx.model);
  request.reference_images = request.reference_images.map(function (value) { return resolveAsset(ctx, value, "image"); });
  request.reference_audio = request.reference_audio.map(function (value) { return resolveAsset(ctx, value, "audio"); });
  if (request.reference_videos) request.reference_videos = request.reference_videos.map(function (value) { return resolveAsset(ctx, value, "video"); });
  else if (request.reference_video) request.reference_video = resolveAsset(ctx, request.reference_video, "video");
  const content = [{type:"text", text:request.prompt}];
  for (const url of request.reference_images) content.push({type:"image_url",image_url:{url},role:"reference_image"});
  for (const url of request.reference_videos || []) content.push({type:"video_url",video_url:{url},role:"reference_video"});
  for (const url of request.reference_audio) content.push({type:"audio_url",audio_url:{url},role:"reference_audio"});
  const gateway = ctx.upstream && ctx.upstream.kind === "new_api";
  const upstreamModel = !gateway && request.model === "h3-nsfw-opt" ? "h3-nsfw" : !gateway && request.model === "h3-opt" ? "h3" : request.model;
  return {url: root + (gateway ? "/v1/videos" : "/v2/video_generation"), method:"POST", headers, body:{model:upstreamModel,content,duration:request.seconds,resolution:request.resolution+"P",ratio:request.aspect_ratio,enable_continuation:request.enable_continuation}};
}
export function parseSubmitResponse(ctx, response) {
  const body = response.body || {};
  if (ctx.action === "file_upload") {
    // The vendor answers {id: "file_...", input_name, kind, ...}; a gateway
    // upstream answers the presenter shape {id: "task_...", file_id, ...}.
    const fileId = body.file_id || body.id;
    if (typeof fileId !== "string" || !/^file_[A-Za-z0-9]+$/.test(fileId)) throw new Error("H3 upload did not return a file ID");
    const kind = body.kind;
    if (!Object.hasOwn(ASSET_LIMITS, kind)) throw new Error("H3 upload did not return a media type");
    return {
      taskId: ctx.publicTaskId,
      taskData: {
        fileId: fileId,
        inputName: typeof body.input_name === "string" ? body.input_name : "",
        kind: kind,
        width: Number(body.width) || 0,
        height: Number(body.height) || 0,
        size: Number(body.size) || 0,
        credential: assetCredential(ctx),
      },
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  const taskId = body.task_id || body.id;
  if (typeof taskId !== "string" || !taskId) throw new Error("Video submission did not return a task ID");
  return {taskId, taskData:body};
}
export function buildQueryRequest(ctx) {
  const path = ctx.upstream && ctx.upstream.kind === "new_api" ? "/v1/videos/" : "/v2/query/video_generation/";
  return {url:ctx.baseUrl.replace(/\/+$/, "") + path + encodeURIComponent(ctx.taskId),method:"GET",headers:{Authorization:"Bearer " + ctx.apiKey}};
}
export function parseTaskResult(ctx, body) {
  const t = ctx.upstream && ctx.upstream.kind === "new_api" ? body || {} : body && body.task || {};
  const status = {queued:"QUEUED",pending:"QUEUED",running:"IN_PROGRESS",processing:"IN_PROGRESS",in_progress:"IN_PROGRESS",succeeded:"SUCCESS",completed:"SUCCESS",failed:"FAILURE",cancelled:"FAILURE"}[t.status] || "UNKNOWN";
  const out = {status};
  if (status === "FAILURE") out.reason = t.error && t.error.message || "Video generation failed";
  const percent = typeof t.progress === "number" ? t.progress : typeof t.progress === "string" && /^\d+(?:\.\d+)?%$/.test(t.progress) ? Number(t.progress.slice(0, -1)) : t.progress && t.progress.percent;
  if (typeof percent === "number" && Number.isFinite(percent) && percent >= 0 && percent <= 100) out.progress = String(percent) + "%";
  return out;
}
export function listArtifacts(task) {
  if (task.action === "file_upload") return [];
  return task.status === "SUCCESS" ? [{key:"video",type:"video",mimeType:"video/mp4"}] : [];
}
export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "video") throw new Error("artifact_not_found");
  const path = ctx.upstream && ctx.upstream.kind === "new_api" ? "/v1/videos/" : "/v2/video_generation/";
  return {url:ctx.baseUrl.replace(/\/+$/, "") + path + encodeURIComponent(ctx.upstreamTaskId) + "/content",method:ctx.clientRequest.method,headers:{Authorization:"Bearer " + ctx.apiKey}};
}
export function extractUsage(ctx) {
  if (ctx.action === "file_upload") return {seconds: 0};
  const body = ctx.requestBody || {};
  const model = ctx.upstreamModel || body.model || ctx.model;
  if (model === "h3-nsfw" || model === "h3-nsfw-opt") {
    const request = videoRequest(body, model);
    // Facts carry the same enum values as the request body: the host validates
    // the resolved request against this schema before submission.
    return {seconds: request.seconds, resolution: request.resolution};
  }
  const seconds = Number(body.seconds || body.duration || 4);
  return {seconds:Number.isFinite(seconds) && seconds > 0 ? seconds : 4};
}
export const native = {
  upload(ctx) {
    if (!ctx.body || ctx.body.kind !== "multipart") throw new Error("Upload requires multipart/form-data");
    const { fields, files } = ctx.body;
    if (Object.keys(fields).some(function (key) { return key !== "model"; })) throw new Error("Upload accepts only a model form field");
    const model = fields.model ? fields.model[0] : "h3-nsfw";
    if ((fields.model && fields.model.length !== 1) || !Object.hasOwn(WORKFLOWS, model))
      throw new Error("model is not supported by this plugin");
    if (files.length !== 1 || files[0].field !== "file") throw new Error("Upload exactly one file in the file field");
    const file = files[0];
    const kind = String(file.mimeType || "").split("/")[0];
    if (!Object.hasOwn(UPLOAD_SUFFIXES, kind)) throw new Error("Upload an image, video or audio file");
    const suffix = "." + String(file.filename || "").split(".").pop().toLowerCase();
    if (!file.filename || !UPLOAD_SUFFIXES[kind].includes(suffix)) throw new Error("Unsupported file extension for this media type");
    if (!(file.size > 0) || file.size > ASSET_LIMITS[kind] * 1024 * 1024)
      throw new Error("File is empty or exceeds the " + kind + " size limit");
    return {kind:"submit", model:model, action:"file_upload", requestBody:{fileRef:file.ref, filename:file.filename}};
  },
  uploaded(_ctx, task) {
    return {id:task.task_id, file_id:task.data.fileId, kind:task.data.kind, width:task.data.width, height:task.data.height, size:task.data.size};
  },
};
export const protocols = {openai_video:{
  decodeRequest(ctx) {
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
    const request = videoRequest(ctx.body.value, ctx.upstreamModel || ctx.model);
    const intent = {kind:"submit",model:ctx.model,action:"video_generation",requestBody:request};
    const references = request.reference_images.concat(request.reference_audio, request.reference_videos || []);
    const assetIDs = references.filter(isAssetID);
    if (assetIDs.length) intent.originTaskIds = assetIDs;
    return intent;
  },
  render(_ctx,task) {
    const output={object:"video"};
    if (task.status === "SUCCESS") output.video_url="/v1/videos/"+task.task_id+"/content";
    if (task.status === "FAILURE") output.error={code:"video_generation_failed",message:task.fail_reason || "Video generation failed"};
    return output;
  }
}};

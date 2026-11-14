import { afterAll, afterEach, beforeEach, expect, test } from "bun:test";
import { AxiosError, type InternalAxiosRequestConfig } from "axios";
import type { AiConfig, ApiCallFormat, ModelRequestProfile } from "../src/stores/use-config-store";

const originalStorage = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
const values = new Map<string, string>();
Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => values.set(key, value),
        removeItem: (key: string) => values.delete(key),
    },
});

const { defaultConfig } = await import("../src/stores/use-config-store");
const { providerAxios } = await import("../src/services/api/provider-transport");
const { requestGeneration, requestEdit } = await import("../src/services/api/image");
const { createVideoGenerationTask } = await import("../src/services/api/video");
const { default: i18n } = await import("../src/i18n");
const originalAdapter = providerAxios.defaults.adapter;
let requests: InternalAxiosRequestConfig[];

beforeEach(() => {
    requests = [];
    providerAxios.defaults.adapter = async (config) => {
        requests.push(config);
        const data = config.url?.includes("generateContent")
            ? { candidates: [{ content: { parts: [{ inlineData: { mimeType: "image/png", data: "AAAA" } }] } }] }
            : config.url?.endsWith("/videos")
              ? { id: "test-video-task", status: "queued" }
              : { data: [{ b64_json: "AAAA" }] };
        return { config, data, headers: {}, status: 200, statusText: "OK" };
    };
});

afterEach(() => {
    providerAxios.defaults.adapter = originalAdapter;
});

afterAll(() => {
    if (originalStorage) Object.defineProperty(globalThis, "localStorage", originalStorage);
    else Reflect.deleteProperty(globalThis, "localStorage");
});

function configFor(capability: "image" | "video", profile: ModelRequestProfile = "auto", format: ApiCallFormat = "openai"): AiConfig {
    return {
        ...defaultConfig,
        model: "test::future-model",
        count: "1",
        size: "1024x1024",
        videoMode: "frames",
        channels: [
            {
                id: "test",
                name: "Test",
                baseUrl: "https://provider.example",
                apiKey: "test-key",
                apiFormat: format,
                models: [{ name: "future-model", capability, requestProfile: profile }],
            },
        ],
    };
}

const references = [
    { id: "first", dataUrl: "data:image/png;base64,AAAA" },
    { id: "last", dataUrl: "data:image/png;base64,AQEB" },
];
const bodyOf = (request: InternalAxiosRequestConfig) => JSON.parse(request.data as string);

test("image quality is independent of pixel size and generation keeps the upstream timeout", async () => {
    const signal = new AbortController().signal;
    for (const quality of ["low", "max"]) {
        await requestGeneration({ ...configFor("image"), quality, size: "1:1" }, "test", { signal });
        const request = requests.at(-1)!;
        expect(bodyOf(request)).toMatchObject({ model: "future-model", quality, size: "1024x1024" });
        expect(request.timeout).toBe(600_000);
        expect(request.signal).toBe(signal);
        expect(request.headers.get("Authorization")).toBe("Bearer test-key");
    }
});

test("Gemini sends the selected resolution for a model without a recognized name", async () => {
    await requestGeneration({ ...configFor("image", "auto", "gemini"), size: "2048x2048" }, "test");
    expect(requests).toHaveLength(1);
    expect(bodyOf(requests[0]).generationConfig.imageConfig).toMatchObject({ imageSize: "2K", aspectRatio: "1:1" });
    expect(requests[0].timeout).toBe(600_000);
});

test("multipart image edits retain their references, cancellation, and timeout", async () => {
    const signal = new AbortController().signal;
    await requestEdit(configFor("image", "openai-multipart"), "edit", references, { signal });
    expect(requests).toHaveLength(1);
    expect((requests[0].data as FormData).getAll("image[]")).toHaveLength(2);
    expect(requests[0].timeout).toBe(600_000);
    expect(requests[0].signal).toBe(signal);
});

test("ModuRelay JSON image profiles preserve their reference contracts and get the same timeout", async () => {
    for (const profile of ["compatible-json", "aistars-json", "xai-json"] as const) {
        await requestEdit(configFor("image", profile), "edit", references);
        const request = requests.at(-1)!;
        const body = bodyOf(request);
        expect(request.timeout).toBe(600_000);
        if (profile === "compatible-json") expect(body.images).toEqual(references.map((image) => image.dataUrl));
        if (profile === "aistars-json") expect(body.metadata.images).toEqual(references.map((image) => image.dataUrl));
        if (profile === "xai-json") expect(body.reference_images).toEqual(references.map((image) => ({ url: image.dataUrl })));
    }
    expect(requests).toHaveLength(3);
});

test("a JSON image timeout reports failure without resubmitting the billable request", async () => {
    providerAxios.defaults.adapter = async (config) => {
        requests.push(config);
        throw new AxiosError("timeout", "ECONNABORTED", config);
    };
    await expect(requestEdit(configFor("image", "compatible-json"), "edit", references)).rejects.toThrow(i18n.t("apiErrors.imageTimeout"));
    expect(requests).toHaveLength(1);
});

test("video multipart gains images and ratio while retaining first and last frame fields", async () => {
    const task = await createVideoGenerationTask({ ...configFor("video", "openai-multipart"), size: "1280x720" }, "video", references);
    expect(task.id).toBe("test-video-task");
    const body = requests[0].data as FormData;
    expect(body.get("ratio")).toBe("16:9");
    expect(body.getAll("images")).toHaveLength(2);
    expect(body.get("first_frame")).toBeInstanceOf(File);
    expect(body.get("last_frame")).toBeInstanceOf(File);
});

test("video JSON profiles retain their own contracts without receiving multipart aliases", async () => {
    for (const profile of ["xai-json", "aistars-json"] as const) {
        await createVideoGenerationTask({ ...configFor("video", profile), size: "1280x720" }, "video", references);
        const body = bodyOf(requests.at(-1)!);
        expect(body.ratio).toBeUndefined();
        expect(body.images).toBeUndefined();
        if (profile === "xai-json") {
            expect(body.aspect_ratio).toBe("16:9");
            expect(body.image).toEqual({ url: references[0].dataUrl });
        } else {
            expect(body.metadata.images).toEqual(references.map((image) => image.dataUrl));
            expect(body.metadata.mode_type).toBe("frames2video");
        }
    }
});

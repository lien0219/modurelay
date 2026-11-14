import { expect, test, type Page } from "@playwright/test";
import type { CanvasProject } from "../src/stores/canvas/use-canvas-store";

const APP_BASE = "/infinite-canvas";
const PROJECT_ID = "upstream-sync-regression";

async function seedCanvas(page: Page, theme = "dark", withAlternatives = false) {
    await page.goto(`${APP_BASE}/config`);
    await page.evaluate(
        ({ theme, id, withAlternatives }) => {
            const canvas = document.createElement("canvas");
            canvas.width = 2000;
            canvas.height = 1200;
            const context = canvas.getContext("2d")!;
            context.fillStyle = "#4f46e5";
            context.fillRect(0, 0, canvas.width, canvas.height);
            const content = canvas.toDataURL("image/png");
            const metadata = {
                content,
                naturalWidth: 2000,
                naturalHeight: 1200,
                status: "success",
                prompt: "Retain original image",
                images: [{ id: "original-image", content, naturalWidth: 2000, naturalHeight: 1200, status: "success", bytes: 0, mimeType: "image/png" }],
                primaryImageId: "original-image",
            };
            if (withAlternatives) metadata.images.push({ ...metadata.images[0], id: "alternate-image" });
            const project = {
                id,
                title: "Upstream sync regression",
                createdAt: new Date().toISOString(),
                updatedAt: new Date().toISOString(),
                nodes: [
                    { id: "reference", type: "text", title: "Reference text", position: { x: -600, y: 0 }, width: 240, height: 120, metadata: { content: "Original reference", status: "success" } },
                    { id: "image", type: "image", title: "Original image", position: { x: 0, y: 0 }, width: 340, height: 204, metadata },
                ],
                connections: [{ id: "reference-edge", fromNodeId: "reference", toNodeId: "image" }],
                chatSessions: [],
                activeChatId: null,
                backgroundMode: "blank",
                showImageInfo: false,
                viewport: { x: (window.innerWidth - 340) / 2, y: 100, k: 1 },
            };
            const name = "infinite-canvas:canvas_store";
            localStorage.setItem(`${name}:pending`, JSON.stringify({ name, value: JSON.stringify({ state: { projects: [project], deletedProjects: [] }, version: 0 }) }));
            localStorage.setItem("canvas-side-panel-open", "0");
            localStorage.setItem("theme", theme);
        },
        { theme, id: PROJECT_ID, withAlternatives },
    );
    await page.goto(`${APP_BASE}/canvas/${PROJECT_ID}`);
    await expect(page.locator('[data-node-id="image"]')).toBeVisible();
}

async function readProject(page: Page): Promise<CanvasProject> {
    return page.evaluate(async () => {
        const raw = await new Promise<string>((resolve, reject) => {
            const open = indexedDB.open("infinite-canvas");
            open.onerror = () => reject(open.error);
            open.onsuccess = () => {
                const database = open.result;
                const transaction = database.transaction("app_state", "readonly");
                transaction.oncomplete = () => database.close();
                const request = transaction.objectStore("app_state").get("infinite-canvas:canvas_store");
                request.onerror = () => reject(request.error);
                request.onsuccess = () => resolve(request.result);
            };
        });
        return JSON.parse(raw).state.projects[0];
    });
}

test("large-image previews stay local and copying a node preserves incoming references", async ({ page }) => {
    await seedCanvas(page);
    await expect.poll(async () => (await readProject(page)).nodes.find((node) => node.id === "image")?.metadata?.storageKey).toBeTruthy();
    const key = (await readProject(page)).nodes.find((node) => node.id === "image")!.metadata!.storageKey!;
    const stored = await page.evaluate(async (key) => {
        const database = await new Promise<IDBDatabase>((resolve, reject) => {
            const open = indexedDB.open("infinite-canvas");
            open.onerror = () => reject(open.error);
            open.onsuccess = () => resolve(open.result);
        });
        const read = (name: string) =>
            new Promise<any>((resolve, reject) => {
                const request = database.transaction(name, "readonly").objectStore(name).get(key);
                request.onerror = () => reject(request.error);
                request.onsuccess = () => resolve(request.result);
            });
        const [original, preview] = await Promise.all([read("image_files"), read("image_previews")]);
        database.close();
        const image = await createImageBitmap(preview.blob);
        const result = { originalType: original.type, previewType: preview.blob.type, width: image.width, height: image.height };
        image.close();
        return result;
    }, key);
    expect(stored.originalType).toBe("image/png");
    expect(stored.previewType).toBe("image/webp");
    expect(Math.max(stored.width, stored.height)).toBeLessThanOrEqual(768);
    expect(JSON.stringify(await readProject(page))).not.toContain("image/webp");

    await page.locator('[data-node-id="image"]').click();
    await page.keyboard.press("Control+c");
    await page.keyboard.press("Control+v");
    await expect.poll(async () => (await readProject(page)).nodes.length).toBe(3);
    const project = await readProject(page);
    const copied = project.nodes.find((node) => node.id !== "image" && node.type === "image")!;
    expect(project.connections).toContainEqual(expect.objectContaining({ fromNodeId: "reference", toNodeId: copied.id }));
    expect(copied.metadata?.storageKey).toBe(key);
    await page.reload();
    await expect(page.locator(`[data-node-id="${copied.id}"] img`).first()).toBeVisible();
    expect((await readProject(page)).connections).toHaveLength(2);
});

test("image nodes can shrink and expand without a React update loop", async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await seedCanvas(page);
    const node = page.locator('[data-node-id="image"]');
    await node.click();
    for (const dx of [-240, 140]) {
        const previousWidth = (await node.boundingBox())!.width;
        const handle = node.locator(".cursor-nwse-resize").last();
        const box = (await handle.boundingBox())!;
        await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + box.width / 2 + dx, box.y + box.height / 2 + dx * 0.6, { steps: 24 });
        await page.mouse.up();
        await expect(node).toBeVisible();
        const resizedWidth = expect.poll(async () => (await node.boundingBox())!.width);
        if (dx < 0) await resizedWidth.toBeLessThan(previousWidth);
        else await resizedWidth.toBeGreaterThan(previousWidth);
        const resized = (await node.boundingBox())!;
        expect(resized.width / resized.height).toBeCloseTo(2000 / 1200, 1);
    }
    await expect(page.getByRole("button", { name: /Open canvas menu|打开画布菜单/ })).toBeVisible();
    expect(errors).toEqual([]);
});

test("image actions become visible when reached with the keyboard", async ({ page }) => {
    await seedCanvas(page);
    await page.mouse.move(0, 0);
    const download = page.locator('[data-node-id="image"]').getByRole("button", { name: /Download|下载/, exact: true });
    await download.focus();
    await expect(download).toHaveCSS("opacity", "1");
    await expect(download).toHaveCSS("pointer-events", "auto");
});

test("expanded image actions become visible when a child receives keyboard focus", async ({ page }) => {
    await seedCanvas(page, "dark", true);
    const node = page.locator('[data-node-id="image"]');
    await node.getByRole("button", { name: /Image group collapsed|图片组已收起/ }).click();
    await page.mouse.move(0, 0);
    const download = node.getByRole("button", { name: /Download|下载/, exact: true }).first();
    await download.focus();
    await expect(download).toBeFocused();
    await expect(download.locator("..")).toHaveCSS("opacity", "1");
    await expect(download.locator("..")).toHaveCSS("pointer-events", "auto");
});

test.describe("touch image actions", () => {
    test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });

    test("downloads are visible and usable without hover", async ({ page }) => {
        await seedCanvas(page);
        expect(await page.evaluate(() => matchMedia("(hover: none)").matches)).toBe(true);
        const download = page.locator('[data-node-id="image"]').getByRole("button", { name: /Download|下载/, exact: true });
        await expect(download).toHaveCSS("opacity", "1");
        await expect(download).toHaveCSS("pointer-events", "auto");
        const downloaded = page.waitForEvent("download");
        await download.tap();
        expect((await downloaded).suggestedFilename()).toMatch(/\.png$/);
    });
});

test("storage diagnostics work without Storage API quota estimates", async ({ page }) => {
    await page.addInitScript(() => Object.defineProperty(navigator, "storage", { configurable: true, value: undefined }));
    await page.goto(`${APP_BASE}/config`);
    await page.getByRole("tab", { name: /Local storage|本地存储/ }).click();
    await expect(page.getByText(/does not provide quota|不提供配额估算/)).toBeVisible();
    await expect(page.getByText(/IndexedDB storage usage|IndexedDB 存储使用情况/)).toBeVisible();
    await expect(page.getByRole("button", { name: /Clean old history|清理过期记录/ })).toBeEnabled();
});

for (const width of [1440, 1024, 430, 390]) {
    for (const theme of ["light", "dark"]) {
        test(`node panel fits ${width}px in ${theme} mode with reduced motion`, async ({ page }) => {
            await page.setViewportSize({ width, height: 900 });
            await page.emulateMedia({ reducedMotion: "reduce" });
            await seedCanvas(page, theme);
            await page.locator('[data-node-id="image"]').click();
            const panel = page.locator('[data-node-panel="image"]');
            await expect(panel).toBeVisible();
            const box = (await panel.boundingBox())!;
            expect(box.width).toBeLessThanOrEqual(width - 16);
            expect(box.x).toBeGreaterThanOrEqual(0);
            expect(box.x + box.width).toBeLessThanOrEqual(width);
            for (const button of await panel.getByRole("button").all()) {
                if (!(await button.isVisible())) continue;
                const control = (await button.boundingBox())!;
                expect(control.x).toBeGreaterThanOrEqual(box.x);
                expect(control.x + control.width).toBeLessThanOrEqual(box.x + box.width);
            }
            await page.screenshot({ path: test.info().outputPath(`canvas-${width}-${theme}.png`) });
        });
    }
}

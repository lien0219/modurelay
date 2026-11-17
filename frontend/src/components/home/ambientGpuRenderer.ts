import type { BufferGeometry, Points, ShaderMaterial, WebGLRenderer } from 'three'
import { loadThree } from '@/utils/threeRuntime'
import { getAmbientProjection, type AmbientCycle, type AmbientScroll } from './ambientFieldGeometry'
import { getAmbientShapeClouds, type AmbientShapeCloud, type AmbientShapeClouds } from './ambientShapeVolume'
import { AMBIENT_PALETTES, getAmbientAppearance } from './ambientParticleAppearance'

export interface AmbientGpuFrame {
  seconds: number
  cycle: AmbientCycle
  scroll: AmbientScroll
  pointer: { x: number; y: number } | null
  isDark: boolean
  reducedMotion: boolean
  delta: number
}

export interface AmbientGpuRenderer {
  readonly count: number
  resize(width: number, height: number, pixelRatio: number): void
  render(frame: AmbientGpuFrame): void
  dispose(): void
}

export function getAmbientGpuBudget(width: number) {
  return width < 600 ? 12288 : width < 1000 ? 24576 : width < 1700 ? 40960 : 49152
}

const vertexShader = /* glsl */ `
  attribute vec3 aColor;
  attribute vec3 aSeed;
  uniform vec2 uViewport;
  uniform vec2 uPointer;
  uniform vec4 uRotation;
  uniform float uPointerActive;
  uniform float uReform;
  uniform float uScale;
  uniform float uTime;
  uniform float uRatio;
  uniform float uSize;
  uniform float uScroll;
  uniform float uScrollOffset;
  uniform float uDark;
  uniform float uWord;
  uniform float uLion;
  uniform float uEntry;
  uniform float uBreath;
  uniform float uTransition;
  uniform float uSpin;
  uniform float uFieldAlpha;
  uniform float uPortraitAlpha;
  uniform vec3 uShadowWarm;
  uniform vec3 uHighlightWarm;
  uniform vec3 uShadowCool;
  uniform vec3 uHighlightCool;
  varying vec3 vColor;
  varying float vAlpha;
  varying float vSpark;
  varying float vStretch;
  varying float vAngle;

  vec3 rotatePoint(vec3 p) {
    vec3 q = vec3(p.x * uRotation.y + p.z * uRotation.x, p.y,
      p.z * uRotation.y - p.x * uRotation.x);
    return vec3(q.x, q.y * uRotation.w - q.z * uRotation.z,
      q.y * uRotation.z + q.z * uRotation.w);
  }
  void main() {
    vec3 p = rotatePoint(position - vec3(0.0, 0.0, 0.07));
    vec3 n = normalize(rotatePoint(normal));
    float perspective = 2.8 / (2.8 - p.z);
    vec2 portrait = vec2(uViewport.x * 0.5, uViewport.y * 0.55)
      + p.xy * uScale * perspective;
    vec2 dust = uViewport * (vec2(0.035, 0.065) + aSeed.xy * vec2(0.93, 0.87));
    // Every point joins the surface; the same seeds return smoothly to the field.
    float arrival = smoothstep(aSeed.z * 0.16, 0.84 + aSeed.z * 0.16, uReform);
    float form = arrival * (1.0 - uScroll * 0.88);
    vec2 xy = mix(dust, portrait, form);
    vec2 center = vec2(uViewport.x * 0.5, uViewport.y * 0.55);
    vec2 radial = xy - center;
    float swirl = uSpin * (0.12 + aSeed.z * 0.08);
    xy = center + mat2(cos(swirl), sin(swirl), -sin(swirl), cos(swirl)) * radial;
    xy += radial / max(length(radial), 1.0) * uTransition
      * min(uViewport.x, uViewport.y) * (0.025 + aSeed.z * 0.025);
    float drift = (1.0 - form);
    xy.x += sin(aSeed.z * 31.0 + uTime * 0.55) * 13.0 * drift;
    xy.y += sin(aSeed.z * 19.0 + uTime * 0.38) * 9.0 * drift;
    xy.y += uScrollOffset * (0.65 + aSeed.z * 0.5) * uScroll;
    xy.y = mod(xy.y + 24.0, uViewport.y + 48.0) - 24.0;
    vec2 away = xy - uPointer;
    float distanceToPointer = length(away);
    float reach = clamp(uViewport.x * 0.13, 90.0, 180.0);
    float force = pow(max(0.0, 1.0 - distanceToPointer / reach), 2.0) * uPointerActive;
    xy += (away / max(distanceToPointer, 1.0)) * force * 11.0;
    gl_Position = vec4(xy.x / uViewport.x * 2.0 - 1.0,
      1.0 - xy.y / uViewport.y * 2.0, -p.z * 0.1, 1.0);
    float diffuse = max(0.0, dot(n, normalize(vec3(-0.42, -0.48, 0.77))));
    float luminance = dot(aColor, vec3(0.2126, 0.7152, 0.0722));
    float warm = smoothstep(0.015, 0.18, aColor.r - aColor.b);
    float rim = pow(1.0 - max(0.0, n.z), 1.7);
    // Source RGB preserves eyes, black stripes, rosettes and feather detail.
    // Contrast comes from shaded RGB, never from fading the entire light portrait.
    float face = uLion * exp(-pow(position.x / 0.23, 2.0)
      - pow((position.y + 0.025) / 0.29, 2.0));
    float tone = pow(clamp(luminance, 0.0, 1.0), mix(0.82, 1.18 - face * 0.38, uDark));
    vec3 shadow = mix(uShadowCool, uShadowWarm, warm);
    vec3 highlight = mix(uHighlightCool, uHighlightWarm, warm);
    vec3 photo = mix(shadow, highlight, tone) * (0.82 + diffuse * 0.18);
    photo = mix(photo, pow(aColor, vec3(0.78)) * (0.92 + diffuse * 0.08), face * uDark * 0.70);
    // Lift the photographed irises without replacing pupils or eyelid detail.
    float eyes = uLion * exp(-pow((abs(position.x) - 0.105) / 0.030, 2.0)
      - pow((position.y + 0.060) / 0.021, 2.0)) * smoothstep(0.10, 0.40, luminance);
    photo += vec3(0.22, 0.14, 0.035) * eyes * uDark * warm;
    photo *= 1.0 - (uLion - face) * uDark * 0.12;
    // Dark fur stays dark; only bright source strands receive warm/cool rim light.
    photo += mix(vec3(0.04, 0.075, 0.10), vec3(0.08, 0.045, 0.01), warm)
      * rim * tone * uDark;
    vec3 wordColor = mix(uHighlightCool, uHighlightWarm, smoothstep(0.15, 0.85, aSeed.x));
    photo = mix(photo, wordColor * (0.76 + diffuse * 0.24), uWord);
    vec3 fieldColor = mix(mix(uShadowCool, uHighlightCool, 0.60),
      mix(uShadowWarm, uHighlightWarm, 0.63), smoothstep(0.18, 0.82, aSeed.x));
    vColor = mix(fieldColor, photo, arrival);
    float reading = 1.0 - 0.46 * exp(-0.5 * (
      pow((xy.x - uViewport.x * 0.5) / min(uViewport.x * 0.36, 500.0), 2.0)
      + pow((xy.y - uViewport.y * 0.29) / min(uViewport.y * 0.29, 250.0), 2.0)));
    float edge = smoothstep(0.0, 24.0, xy.x) * smoothstep(0.0, 24.0, uViewport.x - xy.x)
      * smoothstep(0.0, 36.0, xy.y) * smoothstep(0.0, 36.0, uViewport.y - xy.y);
    float detail = mix(0.72 + luminance * 0.28, 0.30 + sqrt(luminance) * 0.70, uDark);
    detail = mix(detail, 0.86, uWord);
    float field = uFieldAlpha * mix(0.60, 1.0, aSeed.z);
    float surface = uPortraitAlpha * mix(detail, max(detail, 0.80), face * uDark);
    vAlpha = reading * edge * mix(field, surface, arrival) * uEntry * uBreath;
    vSpark = step(0.985, aSeed.z) * (0.40 + uBreath * 0.60) * (0.45 + uDark * 0.55);
    vStretch = 1.0 + uTransition * 0.85;
    vAngle = atan(radial.y, radial.x) + swirl;
    gl_PointSize = uRatio * uSize * mix(1.0, perspective, arrival)
      * (0.72 + aSeed.z * 0.48) * (1.0 + vSpark * 0.35 + uTransition * 0.55)
      * mix(0.90 + uBreath * 0.10, 1.20, arrival);
  }
`

const fragmentShader = /* glsl */ `
  varying vec3 vColor;
  varying float vAlpha;
  varying float vSpark;
  varying float vStretch;
  varying float vAngle;
  void main() {
    vec2 uv = gl_PointCoord - vec2(0.5);
    vec2 rotated = mat2(cos(vAngle), sin(vAngle), -sin(vAngle), cos(vAngle)) * uv;
    float radius = length(vec2(rotated.x, rotated.y * vStretch)) * 2.0;
    if (radius > 1.0) discard;
    float core = 1.0 - smoothstep(0.28, 1.0, radius);
    float halo = exp(-radius * radius * 4.5) * vSpark * 0.24;
    gl_FragColor = vec4(vColor + vSpark * core * 0.035, vAlpha * (core + halo));
  }
`

/** A single Points draw; cloud buffers change only on a shape/budget transition. */
export async function createAmbientGpuRenderer(
  canvas: HTMLCanvasElement,
  onFailure: () => void,
  signal?: AbortSignal
): Promise<AmbientGpuRenderer | null> {
  if (typeof window.WebGL2RenderingContext === 'undefined' || signal?.aborted) return null
  let context: WebGL2RenderingContext | null
  const attributes: WebGLContextAttributes = { alpha: true, antialias: false, powerPreference: 'low-power' }
  try {
    context = canvas.getContext('webgl2', attributes)
  } catch {
    return null
  }
  // A browser can expose WebGL2 while policy, drivers or context limits deny it.
  if (!context) return null
  let renderer: WebGLRenderer | null = null
  let geometry: BufferGeometry | null = null
  let material: ShaderMaterial | null = null
  let points: Points | null = null
  let disposed = false
  let listening = false
  const lose = (event: Event) => {
    event.preventDefault()
    if (!disposed) onFailure()
  }
  function dispose() {
    if (disposed) return
    disposed = true
    signal?.removeEventListener('abort', dispose)
    if (listening) canvas.removeEventListener('webglcontextlost', lose)
    geometry?.dispose()
    material?.dispose()
    renderer?.dispose()
    if (renderer) renderer.forceContextLoss()
    else context?.getExtension?.('WEBGL_lose_context')?.loseContext()
    geometry = null
    material = null
    points = null
    renderer = null
    context = null
  }
  try {
    signal?.addEventListener('abort', dispose, { once: true })
    const THREE = await loadThree()
    if (disposed || signal?.aborted || context?.isContextLost?.()) {
      dispose()
      return null
    }
    renderer = new THREE.WebGLRenderer({ canvas, context: context!, ...attributes })
    renderer!.setClearColor(0, 0)
    const scene = new THREE.Scene()
    const camera = new THREE.Camera()
    geometry = new THREE.BufferGeometry()
    const uniforms = {
      uViewport: { value: new THREE.Vector2(1, 1) },
      uPointer: { value: new THREE.Vector2(-1000, -1000) },
      uRotation: { value: new THREE.Vector4(0, 1, 0, 1) },
      uPointerActive: { value: 0 }, uReform: { value: 0 }, uScale: { value: 1 },
      uTime: { value: 0 }, uRatio: { value: 1 }, uSize: { value: 2.6 },
      uScroll: { value: 0 }, uScrollOffset: { value: 0 }, uDark: { value: 0 }, uWord: { value: 0 },
      uLion: { value: 0 },
      uEntry: { value: 0 }, uBreath: { value: 1 }, uTransition: { value: 0 }, uSpin: { value: 0 },
      uFieldAlpha: { value: 0 }, uPortraitAlpha: { value: 0 },
      uShadowWarm: { value: new THREE.Vector3() }, uHighlightWarm: { value: new THREE.Vector3() },
      uShadowCool: { value: new THREE.Vector3() }, uHighlightCool: { value: new THREE.Vector3() }
    }
    material = new THREE.ShaderMaterial({
      vertexShader, fragmentShader, uniforms, transparent: true,
      depthTest: false, depthWrite: false, blending: THREE.NormalBlending
    })
    points = new THREE.Points(geometry, material)
    points!.frustumCulled = false
    scene.add(points)
    canvas.addEventListener('webglcontextlost', lose)
    listening = true
    let count = 0
    let width = 0
    let height = 0
    let pixelRatio = 0
    let clouds: AmbientShapeClouds
    let shape = ''
    let currentCloud: AmbientShapeCloud | null = null
    let scrollOffset = 0
    const pose = getAmbientProjection(0)
    const cameraPointer = { x: 0, y: 0, active: 0 }
    const appearance = getAmbientAppearance(0, false, true, { phase: 'hold', shape: 'ai', reform: 1 })
    const api: AmbientGpuRenderer = {
      get count() { return count },
      resize(nextWidth, nextHeight, ratio) {
        if (disposed) return
        const boundedWidth = Math.max(1, nextWidth)
        const boundedHeight = Math.max(1, nextHeight)
        const ratioValue = Math.min(1.5, Math.max(1, ratio))
        const changedSize = boundedWidth !== width || boundedHeight !== height
        width = boundedWidth
        height = boundedHeight
        const nextCount = getAmbientGpuBudget(width)
        if (ratioValue !== pixelRatio) {
          renderer!.setPixelRatio(ratioValue)
          pixelRatio = ratioValue
        }
        if (changedSize) renderer!.setSize(width, height, false)
        uniforms.uViewport.value.set(width, height)
        uniforms.uRatio.value = ratioValue
        uniforms.uSize.value = width < 600 ? 2.1 : width < 1000 ? 2.6 : 3.1
        if (count !== nextCount) {
          // Dispose old GPU buffers at a breakpoint; reuse the new buffers for all seven shapes.
          geometry!.dispose()
          geometry = new THREE.BufferGeometry()
          points!.geometry = geometry!
          count = nextCount
          clouds = getAmbientShapeClouds(count)
          const seeds = new Float32Array(count * 3)
          for (let index = 0; index < seeds.length; index++) {
            const value = Math.sin((index + 1) * 127.1 + 311.7) * 43758.5453
            seeds[index] = value - Math.floor(value)
          }
          geometry!.setAttribute('aSeed', new THREE.BufferAttribute(seeds, 3))
          for (const attribute of ['position', 'normal', 'aColor']) {
            geometry!.setAttribute(attribute, new THREE.BufferAttribute(new Float32Array(count * 3), 3))
          }
          geometry!.setDrawRange(0, count)
          shape = ''
          currentCloud = null
        }
      },
      render(frame) {
        if (disposed || !clouds) return
        const cloud = clouds[frame.cycle.shape]
        if (shape !== frame.cycle.shape || currentCloud !== cloud) {
          for (const [name, values] of [
            ['position', cloud.positions], ['normal', cloud.normals], ['aColor', cloud.colors]
          ] as const) {
            const attribute = geometry!.getAttribute(name)
            attribute.array.set(values)
            attribute.needsUpdate = true
          }
          shape = frame.cycle.shape
          currentCloud = cloud
        }
        const ease = frame.reducedMotion ? 1 : 1 - Math.exp(-frame.delta / 0.40)
        const pointer = frame.reducedMotion ? null : frame.pointer
        cameraPointer.x += ((pointer ? pointer.x / width * 2 - 1 : 0) - cameraPointer.x) * ease
        cameraPointer.y += ((pointer ? pointer.y / height * 2 - 1 : 0) - cameraPointer.y) * ease
        cameraPointer.active += ((frame.pointer && !frame.reducedMotion ? 1 : 0) - cameraPointer.active) * ease
        getAmbientProjection(frame.reducedMotion ? 0 : frame.seconds, cameraPointer.x, cameraPointer.y, pose)
        uniforms.uRotation.value.set(pose.sinYaw, pose.cosYaw, pose.sinPitch, pose.cosPitch)
        uniforms.uPointer.value.set(frame.pointer?.x ?? -1000, frame.pointer?.y ?? -1000)
        uniforms.uPointerActive.value = frame.reducedMotion ? 0 : cameraPointer.active
        uniforms.uScale.value = Math.min(width * 0.94, height * 0.86 / cloud.aspect, 1500)
        uniforms.uReform.value = frame.cycle.reform
        uniforms.uTime.value = frame.reducedMotion ? 0 : frame.seconds
        uniforms.uDark.value = frame.isDark ? 1 : 0
        uniforms.uWord.value = shape === 'ai' || shape === 'modurelay' ? 1 : 0
        uniforms.uLion.value = shape === 'lion' ? 1 : 0
        getAmbientAppearance(frame.seconds, frame.isDark, frame.reducedMotion, frame.cycle, appearance)
        uniforms.uEntry.value = appearance.entry
        uniforms.uBreath.value = appearance.breath
        uniforms.uTransition.value = appearance.transition
        uniforms.uSpin.value = appearance.spin
        uniforms.uFieldAlpha.value = appearance.fieldAlpha
        uniforms.uPortraitAlpha.value = appearance.portraitAlpha
        const palette = AMBIENT_PALETTES[frame.isDark ? 'dark' : 'light']
        uniforms.uShadowWarm.value.set(...palette.shadowWarm)
        uniforms.uHighlightWarm.value.set(...palette.highlightWarm)
        uniforms.uShadowCool.value.set(...palette.shadowCool)
        uniforms.uHighlightCool.value.set(...palette.highlightCool)
        uniforms.uScroll.value = frame.reducedMotion ? 0 : frame.scroll.activity
        // Wrap each particle after its depth multiplier in the shader. Wrapping
        // this shared offset first would jump the whole cloud by different amounts.
        scrollOffset += frame.scroll.velocity * frame.delta
        if (frame.scroll.activity < 0.001) scrollOffset = 0
        uniforms.uScrollOffset.value = scrollOffset
        renderer!.render(scene, camera)
      },
      dispose
    }
    return api
  } catch {
    dispose()
    return null
  }
}

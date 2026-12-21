import { firefox } from "./graphics";
import { hash } from "./hash";
import type { Collector } from "./types";

type UserAgentData = {
  brands: { brand: string; version: string }[];
  mobile: boolean;
  platform: string;
  getHighEntropyValues: (hints: string[]) => Promise<Record<string, unknown>>;
};

type ExtendedNavigator = Navigator & {
  deviceMemory?: number;
  oscpu?: string;
  userAgentData?: UserAgentData;
  keyboard?: { getLayoutMap: () => Promise<Map<string, string>> };
};

type CredentialSupport = typeof PublicKeyCredential & {
  getClientCapabilities?: () => Promise<Record<string, boolean>>;
};

export const extended = navigator as ExtendedNavigator;

export const timezoneName = () =>
  Intl.DateTimeFormat().resolvedOptions().timeZone;

const matches = (query: string) => matchMedia(query).matches;

const firstMatch = (feature: string, values: string[]) =>
  values.find((value) => matches(`(${feature}: ${value})`)) ?? null;

export const environment: Record<string, Collector> = {
  math: () => ({
    value: [
      Math.acos(0.123124234234234242),
      Math.acosh(1e308),
      Math.asin(0.123124234234234242),
      Math.asinh(1),
      Math.atanh(0.5),
      Math.atan(0.5),
      Math.sin(-1e300),
      Math.sinh(1),
      Math.cos(10.000000000123),
      Math.cosh(1),
      Math.tan(-1e300),
      Math.tanh(1),
      Math.exp(1),
      Math.expm1(1),
      Math.log1p(10),
      Math.pow(Math.PI, -100),
      Math.cbrt(100),
      Math.log10(7),
    ],
  }),

  engine: () => {
    let message = "";

    try {
      (null as unknown as { x: number }).x.toString();
    } catch (error) {
      message = error instanceof Error ? error.message : String(error);
    }

    const engines: [string, string][] = [
      ["Cannot read propert", "v8"],
      ["can't access property", "spidermonkey"],
      ["has no properties", "spidermonkey"],
      ["is not an object", "javascriptcore"],
    ];

    const name =
      engines.find(([fragment]) => message.includes(fragment))?.[1] ??
      "unknown";

    return {
      value: { name, message, eval_length: eval.toString().length },
    };
  },

  architecture: () => {
    const floats = new Float32Array(1);
    const bytes = new Uint8Array(floats.buffer);
    floats[0] = Infinity;
    floats[0] = floats[0] - floats[0];

    return { value: bytes[3] };
  },

  screen: (context) => {
    const value = {
      width: screen.width,
      height: screen.height,
      color_depth: screen.colorDepth,
      pixel_depth: screen.pixelDepth,
      device_pixel_ratio: devicePixelRatio,
    };

    return context.resistFingerprinting
      ? { value, status: "spoofed" }
      : { value };
  },

  navigator: (context) => {
    const value = {
      user_agent: navigator.userAgent,
      platform: navigator.platform,
      vendor: navigator.vendor,
      hardware_concurrency: context.brave
        ? null
        : navigator.hardwareConcurrency,
      device_memory: extended.deviceMemory ?? null,
      max_touch_points: navigator.maxTouchPoints ?? 0,
      languages: [...navigator.languages],
      pdf_viewer_enabled: navigator.pdfViewerEnabled ?? null,
      cookie_enabled: navigator.cookieEnabled,
      oscpu: extended.oscpu ?? null,
      product_sub: navigator.productSub,
      plugins: context.brave
        ? []
        : [...navigator.plugins].map((plugin) => plugin.name),
    };

    if (context.resistFingerprinting) {
      return { value, status: "spoofed" };
    }

    return { value };
  },

  ua_data: async () => {
    const data = extended.userAgentData;
    if (!data) return { value: null };

    const high = await data.getHighEntropyValues([
      "architecture",
      "bitness",
      "model",
      "platformVersion",
      "fullVersionList",
      "wow64",
      "formFactors",
    ]);

    return {
      value: {
        brands: data.brands.map(({ brand, version }) => `${brand}/${version}`),
        mobile: data.mobile,
        platform: data.platform,
        architecture: high.architecture ?? null,
        bitness: high.bitness ?? null,
        model: high.model ?? null,
        platform_version: high.platformVersion ?? null,
        full_version_list: high.fullVersionList ?? null,
        wow64: high.wow64 ?? null,
        form_factors: high.formFactors ?? null,
      },
    };
  },

  timezone: (context) => {
    const year = new Date().getFullYear();
    const value = {
      zone: timezoneName(),
      offsets: [
        new Date(year, 0, 1).getTimezoneOffset(),
        new Date(year, 6, 1).getTimezoneOffset(),
      ],
    };

    return context.resistFingerprinting
      ? { value, status: "spoofed" }
      : { value };
  },

  intl: () => {
    const options = Intl.DateTimeFormat().resolvedOptions();

    return {
      value: {
        locale: options.locale,
        calendar: options.calendar,
        numbering_system: options.numberingSystem,
        hour_cycle:
          Intl.DateTimeFormat(undefined, { hour: "numeric" }).resolvedOptions()
            .hourCycle ?? null,
        number: (1234567.891).toLocaleString(),
        date: new Date(Date.UTC(2020, 0, 2, 3, 4, 5)).toLocaleString(
          undefined,
          {
            timeZone: "UTC",
          },
        ),
        collation: ["a", "B", "ä", "z", "Å", "ß"].sort(
          new Intl.Collator().compare,
        ),
      },
    };
  },

  media: () => ({
    value: {
      color_gamut: firstMatch("color-gamut", ["rec2020", "p3", "srgb"]),
      dynamic_range: firstMatch("dynamic-range", ["high", "standard"]),
      forced_colors: matches("(forced-colors: active)"),
      inverted_colors: matches("(inverted-colors: inverted)"),
      monochrome: matches("(monochrome)"),
      contrast: firstMatch("prefers-contrast", [
        "more",
        "less",
        "custom",
        "no-preference",
      ]),
      reduced_motion: matches("(prefers-reduced-motion: reduce)"),
      reduced_transparency: matches("(prefers-reduced-transparency: reduce)"),
      any_pointer: firstMatch("any-pointer", ["fine", "coarse", "none"]),
      any_hover: firstMatch("any-hover", ["hover", "none"]),
    },
  }),

  css: () => ({
    value: [
      "selector(:has(a))",
      "anchor-name: --a",
      "field-sizing: content",
      "text-wrap: balance",
      "text-wrap: pretty",
      "view-transition-name: a",
      "animation-timeline: scroll()",
      "color: color-mix(in srgb, red, blue)",
      "color: oklch(50% 0.1 120)",
      "color: light-dark(red, blue)",
      "container-type: inline-size",
      "interpolate-size: allow-keywords",
      "position-try-fallbacks: flip-block",
      "scrollbar-gutter: stable",
      "hyphenate-character: auto",
      "math-depth: 1",
      "zoom: 1",
      "-webkit-text-stroke: 1px red",
      "-moz-appearance: none",
      "text-box: trim-both cap alphabetic",
      "reading-flow: grid-order",
      "corner-shape: squircle",
      "display: grid-lanes",
      "background-clip: border-area",
    ]
      .map((feature) => (CSS.supports(feature) ? "1" : "0"))
      .join(""),
  }),

  codecs: () => {
    const element = document.createElement("video");
    const types = [
      'video/mp4; codecs="avc1.42E01E"',
      'video/mp4; codecs="hev1.1.6.L93.B0"',
      'video/mp4; codecs="av01.0.05M.08"',
      'video/webm; codecs="vp8"',
      'video/webm; codecs="vp9"',
      'video/ogg; codecs="theora"',
      'audio/mp4; codecs="mp4a.40.2"',
      'audio/mp4; codecs="flac"',
      'audio/webm; codecs="opus"',
      'audio/ogg; codecs="vorbis"',
      "audio/mpeg",
      "audio/wav",
      "audio/x-m4a",
      "application/vnd.apple.mpegurl",
    ];

    const rtc =
      typeof RTCRtpSender === "undefined"
        ? []
        : ["audio", "video"].flatMap(
            (kind) =>
              RTCRtpSender.getCapabilities(kind)?.codecs.map((codec) =>
                `${codec.mimeType} ${codec.sdpFmtpLine ?? ""}`.trim(),
              ) ?? [],
          );

    return {
      value: {
        playback: types.map((type) => element.canPlayType(type)),
        source: types.map((type) =>
          typeof MediaSource === "undefined"
            ? null
            : MediaSource.isTypeSupported(type),
        ),
        rtc: [...new Set(rtc)].sort(),
      },
    };
  },

  storage: async () => {
    const available = (check: () => unknown) => {
      try {
        return !!check();
      } catch {
        return false;
      }
    };

    const estimate =
      firefox || !navigator.storage?.estimate
        ? null
        : await navigator.storage.estimate();

    return {
      value: {
        local_storage: available(() => localStorage),
        session_storage: available(() => sessionStorage),
        indexed_db: available(() => indexedDB),
        cookies: navigator.cookieEnabled,
        quota_gb: estimate?.quota ? Math.round(estimate.quota / 1e9) : null,
      },
    };
  },

  keyboard: async () => {
    if (!extended.keyboard) return { value: null };

    const layout = await extended.keyboard.getLayoutMap();
    const keys = [
      "KeyQ",
      "KeyW",
      "KeyY",
      "KeyZ",
      "KeyA",
      "KeyM",
      "Semicolon",
      "Quote",
      "BracketLeft",
      "BracketRight",
      "Backquote",
      "Backslash",
      "IntlBackslash",
      "Minus",
      "Equal",
      "Digit2",
      "Slash",
      "Comma",
      "Period",
    ];

    return { value: keys.map((code) => layout.get(code) ?? "_").join("") };
  },

  authenticator: async () => {
    if (typeof PublicKeyCredential === "undefined") return { value: null };

    const credential = PublicKeyCredential as CredentialSupport;
    const capabilities = credential.getClientCapabilities
      ? await credential.getClientCapabilities()
      : null;

    return {
      value: {
        platform:
          await credential.isUserVerifyingPlatformAuthenticatorAvailable(),
        conditional: credential.isConditionalMediationAvailable
          ? await credential.isConditionalMediationAvailable()
          : null,
        capabilities,
      },
    };
  },

  vendor_flavors: () => ({
    value: [
      "chrome",
      "safari",
      "__crWeb",
      "__gCrWeb",
      "yandex",
      "__yb",
      "__ybro",
      "__firefox__",
      "__edgeTrackingPreventionStatistics",
      "webkit",
      "oprt",
      "samsungAr",
      "ucweb",
      "UCShellJava",
      "puffinDevice",
    ].filter(
      (name) =>
        (window as unknown as Record<string, unknown>)[name] !== undefined,
    ),
  }),

  speech: async (context) => {
    if (typeof speechSynthesis === "undefined") return { value: null };

    const voices = await new Promise<SpeechSynthesisVoice[]>((resolve) => {
      const initial = speechSynthesis.getVoices();
      if (initial.length > 0) return resolve(initial);

      const timer = setTimeout(() => resolve(speechSynthesis.getVoices()), 400);
      speechSynthesis.addEventListener(
        "voiceschanged",
        () => {
          clearTimeout(timer);
          resolve(speechSynthesis.getVoices());
        },
        { once: true },
      );
    });

    const value = voices
      .map((voice) =>
        [
          voice.name,
          voice.lang,
          voice.localService ? 1 : 0,
          voice.default ? 1 : 0,
        ].join("|"),
      )
      .sort();

    if (value.length === 0) return { value: null };

    const digest = { count: value.length, voices: hash(value.join("\n")) };
    return context.brave
      ? { value: digest, status: "noised" }
      : { value: digest };
  },
};

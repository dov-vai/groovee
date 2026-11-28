import { useEffect, useRef, useState } from "react";
import { Button, Spinner, Tabs } from "@heroui/react";
import { loadScenes, sceneIcon, type Scene, type SceneCategory } from "../api";
import type { SceneConfig } from "../config";
import { cx, PlayingDot } from "./ui";

// The device's built-in scenes, grouped as in the Govee app. Picking one plays
// it straight away: the device runs it by itself, so there's nothing to tune,
// and the pick is saved at once rather than after the usual pause.
//
// There are more categories than fit across a phone, so their row scrolls by
// itself, keeping the one shown in view; on a touch screen a sideways swipe
// over the scenes turns to the next or previous category.

/** How far a swipe goes sideways before it turns the category, in px. */
const SWIPE_MIN = 50;
/** How much more sideways than up or down a swipe must be, so scrolling the
 *  page is never taken for one. */
const SWIPE_RATIO = 1.5;
/** How long after a swipe a click is the swipe's own, in ms. */
const SWIPE_CLICK_MS = 400;

export function ScenePanel({
  model,
  active,
  playing,
  onPick,
}: {
  model: string;
  /** The scene last picked; the category it's in opens first. */
  active: SceneConfig | undefined;
  /** Whether that scene is playing now (rather than another effect). */
  playing: boolean;
  onPick: (scene: SceneConfig) => Promise<void>;
}) {
  const [categories, setCategories] = useState<SceneCategory[] | null>(null);
  const [error, setError] = useState("");
  const [picking, setPicking] = useState<number | null>(null);
  const [attempt, setAttempt] = useState(0); // bumped by "Try again"
  const [tab, setTab] = useState<string | null>(null); // the category shown
  const list = useRef<HTMLDivElement>(null);
  // Turns step categories on, stopping at either end; set once they've loaded.
  const turn = useRef<(step: number) => void>(() => {});
  const swipe = useSwipe((step) => turn.current(step));

  // The category shown is scrolled into its row's view, the row alone: the
  // page stays where it is.
  useEffect(() => {
    const row = list.current;
    const sel = row?.querySelector<HTMLElement>('[data-selected="true"]');
    if (!row || !sel) return;
    const r = row.getBoundingClientRect();
    const t = sel.getBoundingClientRect();
    if (t.left < r.left) row.scrollBy({ left: t.left - r.left, behavior: "smooth" });
    else if (t.right > r.right) row.scrollBy({ left: t.right - r.right, behavior: "smooth" });
  }, [tab, categories]);

  useEffect(() => {
    let live = true;
    setCategories(null);
    setError("");
    loadScenes(model).then(
      (c) => live && setCategories(c),
      (e) => live && setError(String(e)),
    );
    return () => {
      live = false;
    };
  }, [model, attempt]);

  if (error) {
    return (
      <div className="flex flex-col items-center gap-3 py-6 text-center text-sm text-muted">
        <p>Couldn't load this light's scenes from Govee: {error}</p>
        <Button size="sm" variant="outline" onPress={() => setAttempt((a) => a + 1)}>
          Try again
        </Button>
      </div>
    );
  }
  if (!categories) {
    return (
      <p className="flex items-center justify-center gap-2.5 py-6 text-sm text-muted">
        {/* The catalog is cached afterwards; Govee's server can be slow. */}
        <Spinner size="sm" /> Loading scenes from Govee… (only the first time)
      </p>
    );
  }
  if (categories.length === 0) {
    return <p className="py-6 text-center text-sm text-muted">Govee lists no scenes for this light.</p>;
  }

  const pick = async (s: Scene) => {
    setPicking(s.code);
    try {
      await onPick({ name: s.name, code: s.code, param: s.param });
    } finally {
      setPicking(null);
    }
  };

  const isActive = (s: Scene) => active?.code === s.code && active?.name === s.name;
  // One category at a time, as in the Govee app: all of them at once is a long
  // scroll. It opens on the category of the scene that's playing.
  const shown =
    tab ?? categories.find((c) => c.scenes.some(isActive))?.name ?? categories[0].name;
  turn.current = (step) => {
    const next = categories[categories.findIndex((c) => c.name === shown) + step];
    if (next) setTab(next.name);
  };

  return (
    <Tabs selectedKey={shown} onSelectionChange={(k) => setTab(String(k))}>
      {/* HeroUI sizes the row to its tabs (max-content); held to the panel's
          width instead, it scrolls rather than widening everything around it. */}
      <Tabs.List aria-label="Scene categories" className="w-full overflow-x-auto" ref={list}>
        {categories.map((c) => (
          <Tabs.Tab className="gap-1.5 text-xs whitespace-nowrap" id={c.name} key={c.name}>
            {c.name}
            {playing && c.scenes.some(isActive) && <PlayingDot />}
            <Tabs.Indicator />
          </Tabs.Tab>
        ))}
      </Tabs.List>
      {categories.map((c) => (
        <Tabs.Panel className="pt-3" id={c.name} key={c.name}>
          {/* pan-y: the browser keeps scrolling the page up and down, and
              leaves sideways moves to the swipe. */}
          <div
            className="grid touch-pan-y grid-cols-[repeat(auto-fill,minmax(4.5rem,1fr))] gap-1"
            {...swipe}
          >
            {c.scenes.map((s) => (
              <SceneTile
                isActive={playing && isActive(s)}
                isPicking={picking === s.code}
                key={`${s.code}-${s.name}`}
                scene={s}
                onPress={() => void pick(s)}
              />
            ))}
          </div>
        </Tabs.Panel>
      ))}
    </Tabs>
  );
}

/** Calls onSwipe(1) for a finger swept left (the next category) and -1 for one
 *  swept right. Touch only, so a mouse drag does nothing new; and the click a
 *  swipe ends with is swallowed, so it doesn't also play the scene under it. */
function useSwipe(onSwipe: (step: number) => void) {
  const start = useRef<{ x: number; y: number } | null>(null);
  const swipedAt = useRef(0);
  return {
    onPointerDown: (e: React.PointerEvent) => {
      start.current = e.pointerType === "touch" ? { x: e.clientX, y: e.clientY } : null;
    },
    onPointerUp: (e: React.PointerEvent) => {
      const from = start.current;
      start.current = null;
      if (!from) return;
      const dx = e.clientX - from.x;
      const dy = e.clientY - from.y;
      if (Math.abs(dx) < SWIPE_MIN || Math.abs(dx) < SWIPE_RATIO * Math.abs(dy)) return;
      swipedAt.current = Date.now();
      onSwipe(dx < 0 ? 1 : -1);
    },
    // The browser took the touch over (scrolling the page): not a swipe.
    onPointerCancel: () => {
      start.current = null;
    },
    onClickCapture: (e: React.MouseEvent) => {
      if (Date.now() - swipedAt.current < SWIPE_CLICK_MS) {
        e.preventDefault();
        e.stopPropagation();
      }
    },
  };
}

function SceneTile({
  scene,
  isActive,
  isPicking,
  onPress,
}: {
  scene: Scene;
  isActive: boolean;
  isPicking: boolean;
  onPress: () => void;
}) {
  // Govee draws each scene twice for us: on a dark disc, and in white on its
  // highlight blue for the one that's playing.
  const icon = useIcon(isActive ? scene.iconActive || scene.icon : scene.icon);
  return (
    <button
      aria-pressed={isActive}
      className={cx(
        "flex flex-col items-center gap-1.5 rounded-lg px-1 py-2 text-center outline-none transition-colors hover:bg-default focus-visible:ring-2 focus-visible:ring-accent",
        isActive && "text-accent",
      )}
      type="button"
      onClick={onPress}
    >
      <span className="grid size-11 place-items-center">
        {isPicking ? (
          <Spinner size="sm" />
        ) : icon ? (
          <img alt="" className="size-11" draggable={false} src={icon} />
        ) : (
          <span className="size-11 rounded-full bg-default" />
        )}
      </span>
      <span className="line-clamp-2 text-[0.6875rem] leading-tight">{scene.name}</span>
    </button>
  );
}

function useIcon(url: string): string {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let live = true;
    void sceneIcon(url).then((s) => live && setSrc(s));
    return () => {
      live = false;
    };
  }, [url]);
  return src;
}

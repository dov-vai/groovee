import { useEffect, useState } from "react";
import { Button, Spinner } from "@heroui/react";
import { loadScenes, sceneIcon, type Scene, type SceneCategory } from "../api";
import type { SceneConfig } from "../config";
import { SectionHeading, cx } from "./ui";

// The device's built-in scenes, grouped as in the Govee app. Picking one plays
// it straight away: the device runs it by itself, so there's nothing to tune,
// and the pick is saved at once rather than after the usual pause.

export function ScenePanel({
  model,
  active,
  onPick,
}: {
  model: string;
  active: SceneConfig | undefined;
  onPick: (scene: SceneConfig) => Promise<void>;
}) {
  const [categories, setCategories] = useState<SceneCategory[] | null>(null);
  const [error, setError] = useState("");
  const [picking, setPicking] = useState<number | null>(null);
  const [attempt, setAttempt] = useState(0); // bumped by "Try again"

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

  return (
    <>
      {categories.map((c) => (
        <section key={c.name}>
          <SectionHeading>{c.name}</SectionHeading>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(4.5rem,1fr))] gap-1">
            {c.scenes.map((s) => (
              <SceneTile
                isActive={active?.code === s.code && active?.name === s.name}
                isPicking={picking === s.code}
                key={`${s.code}-${s.name}`}
                scene={s}
                onPress={() => void pick(s)}
              />
            ))}
          </div>
        </section>
      ))}
    </>
  );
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

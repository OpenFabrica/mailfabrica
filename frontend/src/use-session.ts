import { setLanguage } from "./i18n";
import { useCallback, useEffect, useRef, useState } from "react";
import { useDeletions } from "./use-message-deletions";
import { execute, snapshot } from "./api";
import type { Params, Snapshot } from "./types";
// useSession 用串行轮询同步多窗口快照，清理时停止所有定时器。
export function useSession() {
  const [state, setState] = useState<Snapshot | null>(null);
  const [error, setError] = useState("");
  const [openingMessage, setOpeningMessage] = useState(false);
  const openingSequence = useRef(0);
  const { remove, ...deletions } = useDeletions(state);
  const latest = useRef<Snapshot | null>(null);
  const active = useRef(true);
  const refresh = useCallback(async () => {
    const next = await snapshot();
    if (active.current && (latest.current?.revision ?? -1) < next.revision) {
      setLanguage(next.prefs.language);
      latest.current = next;
      setState(next);
    }
    return next;
  }, []);
  useEffect(() => {
    active.current = true;
    let timer: ReturnType<typeof setTimeout>;
    let cancelled = false;
    const poll = async () => {
      try {
        await refresh();
      } catch (e) {
        if (active.current) setError(String(e));
      }
      if (!cancelled) timer = setTimeout(poll, 500);
    };
    void poll();
    return () => {
      active.current = false;
      cancelled = true;
      clearTimeout(timer);
    };
  }, [refresh]);
  const run = useCallback(
    async <T = unknown>(
      id: string,
      params: Params = {},
    ): Promise<T | undefined> => {
      setError("");
      const opens =
        (id === "view.select" &&
          params.open !== false &&
          (!Array.isArray(params.keys) || params.keys.length > 0)) ||
        [
          "message.open",
          "view.selectGroup",
          "view.next",
          "view.prev",
          "view.groupNext",
          "view.groupPrev",
        ].includes(id);
      const openingTicket = opens ? ++openingSequence.current : 0;
      let openingStarted = performance.now();
      if (opens) setOpeningMessage(true);
      if (id === "view.scope" || id === "view.search") {
        openingSequence.current++;
        setOpeningMessage(false);
      }
      try {
        if (opens && document.visibilityState === "visible") {
          // 先给浏览器绘制 loading 的机会，再执行可能触发大快照渲染的命令。
          await new Promise<void>((resolve) =>
            requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
          );
          if (openingTicket !== openingSequence.current) return undefined;
          openingStarted = performance.now();
        }
        const deleting =
          id === "message.delete" || id === "folder.deleteMessages";
        const result = deleting
          ? await remove<T>(id, params, latest.current?.view.selected ?? [])
          : await execute<T>(id, params);
        // 删除已受理后由轮询核对。单次快照失败不代表服务端拒绝删除。
        if (deleting) await refresh().catch(() => undefined);
        else await refresh();
        return result;
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
        return undefined;
      } finally {
        if (openingTicket && openingTicket === openingSequence.current) {
          // 缓存命令可能在首帧前完成，保留 200ms 可见过渡，避免 loading 从未被绘制。
          const remaining = 200 - (performance.now() - openingStarted);
          if (remaining > 0)
            await new Promise<void>((resolve) =>
              setTimeout(resolve, remaining),
            );
          if (active.current && openingTicket === openingSequence.current)
            setOpeningMessage(false);
        }
      }
    },
    [refresh, remove],
  );
  return { state, openingMessage, error, setError, run, refresh, ...deletions };
}
export type SessionUI = ReturnType<typeof useSession>;

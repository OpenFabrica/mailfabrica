import { useCallback, useEffect, useRef, useState } from "react";
import { execute } from "./api";
import type { Params, Snapshot } from "./types";

// 两种删除共用受理和核对流程。整目录操作不能用当前分页的邮件键代替。
type Target =
  | { kind: "messages"; keys: string[]; accounts: string[] }
  | { kind: "folder"; account: string; folder: string };
type Job = Target & {
  id: number;
  startedAt: number;
  receipt: { task: string; revision: number } | null;
};
export type MessageDeletion = Extract<Job, { kind: "messages" }>;
type Feedback = { id: number; count: number; error?: string };

// accounts 返回需要等待目录核对的账户。
const accounts = (job: Job) =>
  job.kind === "folder" ? [job.account] : job.accounts;

// failure 只认本次变更或随后发生的账户核对错误。
function failure(jobs: Job[], state: Snapshot) {
  const { errors, errorRevision } = state.status;
  for (let i = errors.length - 1; i >= 0; i--) {
    const [id, message] = errors[i];
    if (
      jobs.some(
        (job) =>
          job.receipt &&
          errorRevision > job.receipt.revision &&
          (job.receipt.task === id ||
            (i === errors.length - 1 && accounts(job).includes(id))),
      )
    )
      return message;
  }
}

// useDeletions 保留已确认的目标，受理后即使首次刷新失败，也由后续快照完成核对。
export function useDeletions(state: Snapshot | null) {
  const [jobs, setJobs] = useState<Job[]>([]);
  const [feedback, setFeedback] = useState<Feedback | null>(null);
  const sequence = useRef(0);
  // 连续按键可能发生在 React 重绘前，去重需要立即看到上一条请求。
  const current = useRef<Job[]>([]);
  const publish = useCallback((next: Job[]) => {
    current.current = next;
    setJobs(next);
  }, []);
  const remove = useCallback(
    async <T>(command: string, params: Params, selected: string[]) => {
      let target: Target;
      if (
        command === "folder.deleteMessages" &&
        typeof params.account === "string" &&
        typeof params.folder === "string"
      ) {
        target = {
          kind: "folder",
          account: params.account,
          folder: params.folder,
        };
      } else if (command === "message.delete") {
        const keys = Array.isArray(params.keys)
          ? params.keys.filter((k): k is string => typeof k === "string")
          : selected;
        const pending = new Set(
          current.current.flatMap((job) =>
            job.kind === "messages" ? job.keys : [],
          ),
        );
        const unique = [...new Set(keys)].filter((k) => !pending.has(k));
        if (!unique.length) return undefined;
        target = {
          kind: "messages",
          keys: unique,
          accounts: [...new Set(unique.map((k) => k.split("/")[0]))],
        };
        params = { ...params, keys: unique };
      } else return execute<T>(command, params);
      const job: Job = {
        ...target,
        id: ++sequence.current,
        startedAt: Date.now(),
        receipt: null,
      };
      publish([...current.current, job]);
      setFeedback(null);
      try {
        const result = await execute<T & { task: string; revision: number }>(
          command,
          params,
        );
        publish(
          current.current.map((item) =>
            item === job ? { ...job, receipt: result } : item,
          ),
        );
        return result;
      } catch (e) {
        publish(current.current.filter((item) => item !== job));
        setFeedback({
          id: job.id,
          count: job.kind === "messages" ? job.keys.length : 0,
          error: e instanceof Error ? e.message : String(e),
        });
        return undefined;
      }
    },
    [publish],
  );
  useEffect(() => {
    if (!state) return;
    const done = current.current.filter(
      (job) =>
        job.receipt &&
        state.revision >= job.receipt.revision &&
        !accounts(job).some((a) => state.status.busyAccounts.includes(a)),
    );
    if (!done.length) return;
    publish(current.current.filter((job) => !done.includes(job)));
    const count = done.reduce(
      (n, job) => n + (job.kind === "messages" ? job.keys.length : 0),
      0,
    );
    setFeedback({
      id: done[done.length - 1].id,
      count,
      error: failure(done, state),
    });
  }, [state, jobs, publish]);
  const deletingFolders = new Set<string>();
  for (const job of jobs) {
    if (
      job.receipt &&
      state &&
      state.revision >= job.receipt.revision &&
      !state.status.busyTasks.includes(job.receipt.task)
    )
      continue;
    if (job.kind === "folder")
      deletingFolders.add(`${job.account}\0${job.folder}`);
    else
      for (const key of job.keys) {
        const [account, , ...path] = key.split("/");
        deletingFolders.add(`${account}\0${path.join("/")}`);
      }
  }
  return {
    remove,
    deleteFeedback: feedback,
    deletingFolders,
    deletionError: state && failure(jobs, state),
    messageDeletions: jobs.filter((job) => job.kind === "messages"),
    folderDeletions: jobs.filter((job) => job.kind === "folder"),
  };
}

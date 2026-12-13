import { t } from "./i18n";
import type { SessionUI } from "./use-session";

// DeletionStatus 统一底栏进度、结果和错误，每次只渲染一条通知，避免旧错误覆盖新状态。
export function DeletionStatus({ ui }: { ui: SessionUI }) {
  const pending =
    ui.messageDeletions.length > 0 || ui.folderDeletions.length > 0;
  const count = pending
    ? ui.messageDeletions.reduce((n, job) => n + job.keys.length, 0)
    : (ui.deleteFeedback?.count ?? 0);
  const failure = pending ? ui.deletionError : ui.deleteFeedback?.error;
  const en = ui.state?.prefs.language === "en";
  let text: string | undefined;
  if (pending) {
    text = failure
      ? t("删除连接异常，正在核对服务器结果…")
      : ui.deletingFolders.size === 0
        ? t("正在核对删除结果…")
        : ui.messageDeletions.length
          ? en
            ? `Deleting ${count} messages in background…`
            : `正在后台删除 ${count} 封邮件…`
          : t("正在后台删除邮件…");
  } else if (failure) {
    text = `${t("删除未全部完成，请检查剩余邮件")}: ${failure}`;
  } else if (count) {
    text = en ? `Deleted ${count} messages` : `已删除 ${count} 封邮件`;
  } else if (ui.deleteFeedback) {
    text = t("删除完成");
  } else if (!ui.error) {
    text = ui.state?.status.errors.at(-1)?.[1];
  }
  if (!text) return null;
  return (
    <footer
      className={`mail-operation-status ${failure || (!pending && !ui.deleteFeedback) ? "error" : ""}`}
      data-testid={
        count
          ? "message.deleteStatus"
          : ui.folderDeletions.length || ui.deleteFeedback
            ? "folder.deleteStatus"
            : "session.status"
      }
      role="status"
      aria-live="polite"
      title={failure ? `${text}\n${failure}` : text}
    >
      <span>{text}</span>
    </footer>
  );
}

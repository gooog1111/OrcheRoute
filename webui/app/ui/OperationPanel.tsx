"use client";

import { useId, useLayoutEffect, useRef } from "react";
import { androidBackPriority } from "../lib/android-back.mjs";
import { useAndroidBack } from "./useAndroidBack";

export type OperationView = {
  state: "idle" | "pending" | "running" | "success" | "error";
  title: string;
  detail: string;
  step: number;
  steps: string[];
  progress?: { current: number; total: number };
};

type OperationAction = { label: string; onClick: () => void; disabled?: boolean };

const progressValue = (value: number, total: number) => {
  if (total < 1024 * 1024) return String(value);
  return `${(value / 1024 / 1024).toFixed(1)} МБ`;
};

type OperationProps = { operation: OperationView | null; onDismiss?: () => void; action?: OperationAction; modal?: boolean };

export function OperationPanel({ operation, onDismiss, action, modal }: OperationProps) {
  if (!operation) return null;
  if (modal && onDismiss) return <OperationDialog operation={operation} onDismiss={onDismiss} action={action} />;
  return <OperationContent operation={operation} onDismiss={onDismiss} action={action} />;
}

function OperationDialog({ operation, onDismiss, action }: { operation: OperationView; onDismiss: () => void; action?: OperationAction }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useAndroidBack(true, androidBackPriority.operation, onDismiss);
  useLayoutEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => { if (element?.open) element.close(); };
  }, []);
  return <dialog
    ref={dialog}
    className="operation-dialog"
    aria-labelledby={titleId}
    onCancel={(event) => { event.preventDefault(); onDismiss(); }}
  >
    <OperationContent operation={operation} onDismiss={onDismiss} action={action} titleId={titleId} />
  </dialog>;
}

function OperationContent({ operation, onDismiss, action, titleId }: { operation: OperationView; onDismiss?: () => void; action?: OperationAction; titleId?: string }) {
  const statusLabel = operation.state === "running" ? "Выполняется" : operation.state === "success" ? "Готово" : operation.state === "error" ? "Ошибка" : operation.state === "pending" ? "Ожидает применения" : "Состояние";
  return <aside className={`operation-panel ${operation.state}`} role={titleId ? undefined : operation.state === "error" ? "alert" : "status"} aria-live="polite">
    <div className="operation-panel-head">
      <span className="operation-indicator" />
      <div><small>{statusLabel}</small><strong id={titleId}>{operation.title}</strong></div>
      {(titleId || operation.state !== "running") && onDismiss && <button type="button" onClick={onDismiss} aria-label="Закрыть статус">×</button>}
    </div>
    <p>{operation.detail}</p>
    {operation.progress && operation.progress.total > 0 && <div className="operation-progress-wrap">
      <div className="operation-progress"><span style={{ width: `${Math.min(100, operation.progress.current / operation.progress.total * 100)}%` }} /></div>
      <small>{progressValue(operation.progress.current, operation.progress.total)} / {progressValue(operation.progress.total, operation.progress.total)}</small>
    </div>}
    {operation.steps.length > 0 && <ol>{operation.steps.map((label, index) => <li key={label} className={index < operation.step || operation.state === "success" ? "done" : index === operation.step && operation.state === "running" ? "active" : index === operation.step && operation.state === "error" ? "failed" : ""}><span>{index < operation.step || operation.state === "success" ? "✓" : index === operation.step && operation.state === "error" ? "!" : index + 1}</span>{label}</li>)}</ol>}
    {action && <div className="operation-actions"><button className={operation.state === "running" ? "secondary-button" : "primary-button"} type="button" disabled={action.disabled} onClick={action.onClick}>{action.label}</button></div>}
  </aside>;
}

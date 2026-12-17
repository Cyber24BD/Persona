import { Events } from "@wailsio/runtime";

export interface ChangedEvent {
  module: string;
  action: string;
  ids: number[] | null;
}

export interface ReminderEvent {
  module: string;
  entityId: number;
  title: string;
  dueDate: string;
  dueTime: string;
}

// onChanged subscribes to backend data change events. It is safe outside the
// Wails runtime (for example in a plain browser preview).
export function onChanged(cb: (e: ChangedEvent) => void): () => void {
  try {
    return Events.On("persona:changed", (ev) => {
      const data = ev?.data as ChangedEvent | null | undefined;
      if (data && typeof data.module === "string") cb(data);
    });
  } catch {
    return () => {};
  }
}

export function onReminder(cb: (e: ReminderEvent) => void): () => void {
  try {
    return Events.On("reminder:fired", (ev) => {
      const data = ev?.data as ReminderEvent | null | undefined;
      if (data && typeof data.title === "string") cb(data);
    });
  } catch {
    return () => {};
  }
}

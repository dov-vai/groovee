import { CheckIcon } from "@phosphor-icons/react";

export interface Status {
  text: string;
  /** Marks a success message, which gets a check next to it. */
  ok?: boolean;
}

export function ActionBar({
  status,
  onSave,
  onSaveAndClose,
}: {
  status: Status | null;
  onSave: () => void;
  onSaveAndClose: () => void;
}) {
  return (
    <div className="actions">
      <button className="ok" onClick={onSaveAndClose}>
        <CheckIcon /> Save &amp; close
      </button>
      <button className="primary" onClick={onSave}>
        Save
      </button>
      <span className="status">
        {status?.ok && <CheckIcon />}
        {status?.text}
      </span>
    </div>
  );
}

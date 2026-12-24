import { useState, type FormEvent } from 'react';
import { postJSON } from '../api';
import type { WorkspaceDTO } from '../domain';

type CreateWorkspaceFormProps = {
  onCreated: (created: WorkspaceDTO) => void;
  setError: (error: string | null) => void;
};

/** Starts a workspace that belongs to the viewer. */
export function CreateWorkspaceForm({ onCreated, setError }: CreateWorkspaceFormProps) {
  const [name, setName] = useState('');
  const [creating, setCreating] = useState(false);

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name.trim()) {
      setError('Enter a workspace name before creating it.');
      return;
    }

    setCreating(true);
    setError(null);
    try {
      const created = await postJSON<WorkspaceDTO>('/api/workspaces', { name: name.trim() });
      setName('');
      onCreated(created);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to create workspace');
    } finally {
      setCreating(false);
    }
  }

  return (
    <form onSubmit={(event) => void create(event)}>
      <label className="block space-y-2 text-sm">
        <span className="text-fg-secondary">Workspace name</span>
        <input className="field py-3" value={name} onChange={(event) => setName(event.target.value)} required />
      </label>
      <button className="btn-primary mt-4 w-full px-4" type="submit" disabled={creating}>
        {creating ? 'Creating…' : 'Create workspace'}
      </button>
    </form>
  );
}

/** Offers a workspace of their own to someone who already belongs to another. */
export function NewWorkspace(props: CreateWorkspaceFormProps) {
  return (
    <details className="mt-4 text-sm">
      <summary className="cursor-pointer text-fg-primary underline underline-offset-4">New workspace</summary>
      <p className="mt-2 mb-3 leading-6 text-fg-secondary">For another collective. You become its owner, and nobody else is in it until you invite them.</p>
      <CreateWorkspaceForm {...props} />
    </details>
  );
}

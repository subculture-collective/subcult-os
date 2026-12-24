import { useMemo, useState } from 'react';
import { api, patchJSON } from '../api';
import type { EventRoleApplicationDTO, EventRoleDTO } from '../domain';
import { loadEventEditorApplications } from '../modules/eventEditor/eventEditorLoaders';
import { applicationReviewStatusOptions, buildRoleNameById, formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { plainWords } from '../modules/plainWords';

type RoleApplicationsPanelProps = {
  eventId: string;
  roles: EventRoleDTO[];
  canReview: boolean;
  notices: PageNotices;
  /** A review can queue a notification and change the participant roster. */
  onReviewed: () => void;
};

type Application = EventRoleApplicationDTO;

const accessNotes: Record<NonNullable<Application['access']>, string> = {
  none: 'not in this workspace',
  invited: 'invited to this workspace',
  member: 'in this workspace',
};

/** People accepted for a role need the workspace to see their shifts. */
function canInvite(application: Application, status: Application['status']) {
  return application.access !== 'member' && (status === 'accepted' || status === 'confirmed');
}

/** Applications for an event's roles. Render it with a key that names the event. */
export function RoleApplicationsPanel({ eventId, roles, canReview, notices, onReviewed }: RoleApplicationsPanelProps) {
  const { data: applications, setData, busy, change } = usePanel<EventRoleApplicationDTO[]>({
    load: () => loadEventEditorApplications(api, eventId),
    loadError: 'Unable to load role applications',
    notices,
  });
  const [drafts, setDrafts] = useState<Record<string, EventRoleApplicationDTO['status']>>({});
  const [invites, setInvites] = useState<Record<string, boolean>>({});
  const roleNameById = useMemo(() => buildRoleNameById(roles), [roles]);

  if (!applications) return null;

  const wantsInvite = (application: Application) => invites[application.id] ?? application.access === 'none';

  function review(application: Application, status: Application['status']) {
    const applicationId = application.id;
    const invite = canInvite(application, status) && wantsInvite(application);
    void change(applicationId, {
      request: () => patchJSON<EventRoleApplicationDTO>(`/api/events/${eventId}/role-applications/${applicationId}`, invite ? { status, invite } : { status }),
      done: (updated) => {
        setData((current) => current?.map((application) => (application.id === applicationId ? updated : application)) ?? null);
        setDrafts((current) => ({ ...current, [applicationId]: updated.status }));
        if (invite) setInvites((current) => ({ ...current, [applicationId]: false }));
        notices.setMessage(invite ? `Application updated. The email to ${application.applicantEmail} invites them to the workspace.` : 'Application updated');
        onReviewed();
      },
      error: 'Unable to review application',
    });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Applications</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Private review</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Owners and members can read submitted role applications. Owners can move each application through review.</p>

      {applications.length > 0 ? (
        <div className="mt-4 space-y-3">
          {applications.map((application) => {
            const selectedStatus = drafts[application.id] ?? application.status;
            const roleName = roleNameById.get(application.roleId) ?? application.roleId;

            return (
              <article key={application.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <p className="text-sm font-semibold text-fg-primary">{application.applicantName}</p>
                    <p className="mt-1 text-sm text-fg-secondary">{application.applicantEmail}{application.access ? ` · ${accessNotes[application.access]}` : ''}</p>
                  </div>
                  <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                    {plainWords(application.status)}
                  </span>
                </div>

                <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                  <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Role {roleName}</span>
                  <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Created {formatDateTime(application.createdAt)}</span>
                  {application.reviewedAt ? <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Reviewed {formatDateTime(application.reviewedAt)}</span> : null}
                </div>

                <p className="mt-3 text-sm leading-6 text-fg-secondary">{application.message || 'No message provided.'}</p>

                {canReview ? (
                  <form
                    className="mt-4 flex flex-wrap items-end gap-3"
                    onSubmit={(submitEvent) => {
                      submitEvent.preventDefault();
                      review(application, selectedStatus);
                    }}
                  >
                    <label className="block min-w-[min(11rem,100%)] space-y-2 text-sm">
                      <span className="text-fg-secondary">Status</span>
                      <select
                        className="field py-3"
                        value={selectedStatus}
                        onChange={(selectEvent) =>
                          setDrafts((current) => ({
                            ...current,
                            [application.id]: selectEvent.target.value as EventRoleApplicationDTO['status'],
                          }))
                        }
                        disabled={busy !== null}
                      >
                        {applicationReviewStatusOptions.map((option) => (
                          <option key={option.value} value={option.value}>
                            {option.label}
                          </option>
                        ))}
                      </select>
                    </label>

                    {canInvite(application, selectedStatus) ? (
                      <label className="flex basis-full items-start gap-3 text-sm">
                        <input type="checkbox" className="mt-1" disabled={busy !== null} checked={wantsInvite(application)}
                          onChange={(changeEvent) => { const wanted = changeEvent.target.checked; setInvites((current) => ({ ...current, [application.id]: wanted })); }} />
                        <span>
                          <span className="text-fg-primary">{application.access === 'invited' ? 'Send the workspace invitation again' : 'Invite them to this workspace as a participant'}</span>
                          <span className="block text-fg-muted">They need it to see their shifts and pick up open ones.</span>
                        </span>
                      </label>
                    ) : null}

                    <button
                      className="btn-primary px-4"
                      type="submit"
                      disabled={busy !== null}
                    >
                      {busy === application.id ? 'Saving…' : 'Update status'}
                    </button>
                  </form>
                ) : null}
              </article>
            );
          })}
        </div>
      ) : (
        <p className="mt-4 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No applications yet.</p>
      )}
    </section>
  );
}

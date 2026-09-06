import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { IIdAndBrief } from '@sneat/core';
import {
  IContactBrief,
  ICreatePersonalInviteResponse,
  INVITE_SERVICE,
} from '@sneat/extension-contactus-contract';
import { Observable } from 'rxjs';
import { map, shareReplay, switchMap, tap } from 'rxjs/operators';

// MemberInvitesService is the one-call surface products use to invite a
// person into a Space with a role — proven first on sneat.club (invite a
// player/parent/staff to a team) and extracted here so every product reuses
// it: it composes the two generic platform operations (contactus
// create_member + invitus personal invite).
//
// NOTE(architecture): invitus is a CANDIDATE FOR ITS OWN EXTENSION REPO — to
// be considered. Today invitus is only a backend module (sneat-core-modules)
// and every invite targets a member CONTACT, so its client surface lives here
// in contactus. The day a non-member invite exists (invite-to-event,
// invite-to-document), invitus should get its own repo/contract/UI and this
// service would split accordingly.
//
// NOTE(contracts): the pure helpers below (memberContactTitle,
// isPendingMember) are contract material; they stay here only until
// @sneat/extension-contactus-contract moves into the sneat-ext-contracts
// repo (founder decision 2026-08-26) — move them with it.
export interface IMemberInviteLink {
  readonly memberID: string;
  readonly inviteID: string;
  readonly pin: string;
}

interface ICreatedMember {
  readonly id: string;
}

@Injectable()
export class MemberInvitesService {
  private readonly api = inject(SneatApiService);
  // By CONTRACT token: the ui lib must not depend on the runtime lib (the
  // dependency points the other way); the host binds INVITE_SERVICE via
  // provideContactus().
  private readonly inviteService = inject(INVITE_SERVICE);
  private pendingMember?: {
    readonly identity: string;
    readonly member$: Observable<ICreatedMember>;
  };

  /**
   * The service is provided by InviteMemberPageComponent, so this pending
   * contact belongs to one visible form. Each submission compares the full
   * form, Space, role, and actor identity before reusing it.
   */
  public resetPendingMember(): void {
    this.pendingMember = undefined;
  }

  // Creates the member contact with the role, then mints the personal invite.
  // When email is given the backend also QUEUES delivery (converged
  // notificator EmailSender); the link is returned either way.
  public invitePersonToSpace(
    spaceID: string,
    role: string,
    firstName: string,
    lastName: string,
    message: string,
    email?: string,
    initiatorUserID?: string,
  ): Observable<IMemberInviteLink> {
    const identity = JSON.stringify({
      initiatorUserID: initiatorUserID || '',
      spaceID,
      role,
      firstName,
      lastName,
      email: email || '',
    });
    if (this.pendingMember?.identity !== identity) {
      this.pendingMember = {
        identity,
        member$: this.api
          .post<ICreatedMember>('contactus/create_member', {
            spaceID,
            type: 'person',
            status: 'active',
            countryID: '--',
            roles: [role],
            names: { firstName, lastName },
            gender: 'unknown',
            ageGroup: 'unknown',
          })
          .pipe(shareReplay({ bufferSize: 1, refCount: false })),
      };
    }
    return this.pendingMember.member$.pipe(
      switchMap((member) =>
        this.linkForMember(spaceID, member.id, message, email),
      ),
      tap(() => this.resetPendingMember()),
    );
  }

  // Get-or-REUSE: calling again for the same member returns the SAME invite,
  // so "copy link" for a pending member is safe to call repeatedly.
  public linkForMember(
    spaceID: string,
    memberID: string,
    message = '',
    email?: string,
  ): Observable<IMemberInviteLink> {
    const toShape = (response: ICreatePersonalInviteResponse) => ({
      memberID,
      inviteID: response.invite.id,
      pin: response.invite.pin || '',
    });
    if (email) {
      const request = {
        spaceID,
        to: { channel: 'email', address: email, memberID },
        message,
        send: true,
      } as unknown as Parameters<
        typeof this.inviteService.createInviteForMember
      >[0];
      return this.inviteService
        .createInviteForMember(request)
        .pipe(map(toShape));
    }
    return this.inviteService
      .getInviteLinkForMember({
        spaceID,
        to: { channel: 'link', memberID },
        message,
      })
      .pipe(map(toShape));
  }

  public removeMember(spaceID: string, contactID: string): Observable<unknown> {
    return this.api.post<unknown>('contactus/remove_space_member', {
      spaceID,
      contactID,
    });
  }
}

// Member contacts store structured names with an EMPTY title — falling back
// straight to the id showed members as "pd" instead of "Pat Dobbs".
// Derivation order: title → first+last → fullName → id.
export function memberContactTitle(
  contact: IIdAndBrief<IContactBrief>,
): string {
  const brief = contact.brief;
  const names = brief.names;
  return (
    brief.title ||
    [names?.firstName, names?.lastName].filter(Boolean).join(' ') ||
    names?.fullName ||
    contact.id
  );
}

// A person contact without a linked userID has not claimed their invite yet.
export function isPendingMember(contact: IIdAndBrief<IContactBrief>): boolean {
  return (contact.brief.type as string) === 'person' && !contact.brief.userID;
}

// Angular's HttpErrorResponse is NOT `instanceof Error`, so a naive
// `err instanceof Error ? err.message : fallback` swallows every backend
// message. Dig the API error message out of the places it actually lives.
export function memberInviteErrorMessage(
  err: unknown,
  fallback: string,
): string {
  const e = err as {
    error?: { error?: { message?: string }; message?: string };
    message?: string;
  };
  return (
    e?.error?.error?.message || e?.error?.message || e?.message || fallback
  );
}

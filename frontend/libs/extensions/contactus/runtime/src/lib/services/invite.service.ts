import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import {
  ICreatePersonalInviteRequest,
  ICreatePersonalInviteResponse,
  IJoinSpaceInfoResponse,
} from '@sneat/extension-contactus-contract';
import { excludeEmpty } from '@sneat/core';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';

@Injectable()
export class InviteService {
  private readonly sneatApiService = inject(SneatApiService);

  public createInviteForMember(
    request: ICreatePersonalInviteRequest,
  ): Observable<ICreatePersonalInviteResponse> {
    const contactID = request.to.memberID;
    return this.sneatApiService.post<ICreatePersonalInviteResponse>(
      'invites/create_invite_for_member',
      excludeEmpty({
        ...request,
        contactID,
        to: {
          ...request.to,
          memberID: undefined,
          contactID,
        },
      }),
    );
  }

  public getInviteLinkForMember(
    request: ICreatePersonalInviteRequest,
  ): Observable<ICreatePersonalInviteResponse> {
    // TODO: Should we pass `request.message`? If not should be excluded from request
    return this.sneatApiService.get<ICreatePersonalInviteResponse>(
      `invites/invite_link_for_member?space=${request.spaceID}&member=${request.to.memberID}`,
    );
  }

  public getSpaceJoinInfo(
    inviteID: string,
    pin: string,
  ): Observable<IJoinSpaceInfoResponse> {
    return this.sneatApiService
      .postAsAnonymous<IJoinSpaceInfoResponse>('space/join_info', {
        inviteID,
        pin,
      })
      .pipe(
        map((response) => ({
          ...response,
          invite: {
            ...response.invite,
            id: inviteID,
            pin,
          },
        })),
      );
  }
}

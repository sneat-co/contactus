import { Injectable, Injector, inject } from '@angular/core';
import { IFilter, SneatApiService } from '@sneat/api';
import { SneatUserService } from '@sneat/auth-core';
import { IIdAndBriefAndOptionalDbo, ISpaceRef } from '@sneat/core';
import {
  IContactBrief,
  IContactDbo,
  IContactContext,
  ICreateContactRequest,
  IContactWithDboAndSpace,
  IChangeMemberRoleRequest,
  IContactsFilter,
  IAddContactCommChannelRequest,
  IContactCommChannelRequest,
  IContactRequest,
  IContactRequestWithOptionalMessage,
  ISetContactsStatusRequest,
  IUpdateContactCommChannelRequest,
  IUpdateContactRequest,
  validateContactRequest,
  validateUpdateContactRequest,
} from '@sneat/extension-contactus-contract';
import {
  ISpaceContext,
  ISpaceItemWithOptionalBriefAndOptionalDbo,
} from '@sneat/space-models';
import { ModuleSpaceItemService } from '@sneat/space-services';
import { ContactusSpaceService } from './contactus-space.service';
import { map, Observable, tap, throwError } from 'rxjs';

import {
  IContactProfile,
  IContactProfileRef,
  ISaveContactProfileRequest,
} from './contact-profile';

@Injectable()
export class ContactService extends ModuleSpaceItemService<
  IContactBrief,
  IContactDbo
> {
  protected contactusSpaceService = inject(ContactusSpaceService);
  private readonly userService = inject(SneatUserService);

  constructor() {
    const sneatApiService = inject(SneatApiService);
    const injector = inject(Injector);
    super(injector, 'contactus', 'contacts', sneatApiService);
    // this.briefService = new TeamItemService<{id: string}, IContactsBrief>('briefs', afs, sneatApiService);
  }

  public createContact(
    spaceRef: ISpaceRef,
    request: ICreateContactRequest,
    endpoint = 'contactus/create_contact',
  ): Observable<IContactWithDboAndSpace> {
    return this.createSpaceItem(endpoint, spaceRef, request);
  }

  public deleteContact(request: IContactRequest): Observable<void> {
    validateContactRequest(request);
    return this.deleteSpaceItem('contactus/delete_contact', request);
  }

  public updateContact(request: IUpdateContactRequest): Observable<void> {
    validateUpdateContactRequest(request);
    return this.sneatApiService.post('contactus/update_contact', request);
  }

  public getContactProfile(ref: IContactProfileRef): Observable<IContactProfile> {
    return this.sneatApiService.post('contactus/get_contact_profile', ref);
  }

  public saveContactProfile(
    request: ISaveContactProfileRequest,
  ): Observable<IContactProfile> {
    return this.sneatApiService.post('contactus/save_contact_profile', request);
  }

  public addContactCommChannel(
    request: IAddContactCommChannelRequest,
  ): Observable<void> {
    return this.sneatApiService.post(
      'contactus/add_contact_comm_channel',
      request,
    );
  }

  public updateContactCommChannel(
    request: IUpdateContactCommChannelRequest,
  ): Observable<void> {
    return this.sneatApiService.post(
      'contactus/update_contact_comm_channel',
      request,
    );
  }

  public deleteContactCommChannel(
    request: IContactCommChannelRequest,
  ): Observable<void> {
    return this.sneatApiService.post(
      'contactus/delete_contact_comm_channel',
      request,
    );
  }

  public setContactsStatus(
    request: ISetContactsStatusRequest,
  ): Observable<void> {
    if (!request.contactIDs?.length) {
      return throwError(() => 'at least 1 contact is required');
    }
    return this.sneatApiService.post('contactus/set_contacts_status', request);
  }

  watchContactsWithRole(
    space: ISpaceContext,
    role: string,
    status: 'active' | 'archived' = 'active',
    filter?: readonly IFilter[],
  ): Observable<IIdAndBriefAndOptionalDbo<IContactBrief, IContactDbo>[]> {
    filter = [
      ...(filter || []),
      { field: 'roles', operator: '==', value: role },
    ];
    return this.watchSpaceContacts(space, status, filter);
  }

  public watchSpaceContacts(
    space: ISpaceContext,
    status: 'active' | 'archived' = 'active',
    filter?: readonly IFilter[],
  ): Observable<IIdAndBriefAndOptionalDbo<IContactBrief, IContactDbo>[]> {
    filter = [
      {
        field: 'status',
        value: status,
        operator: '==',
      },
      {
        field: 'parentContactID',
        operator: '==',
        value: '',
      },
      ...(filter || []),
    ];
    return this.watchModuleSpaceItemsWithSpaceRef<IContactDbo>(space, {
      filter,
    });
  }

  watchContactById(
    space: ISpaceContext,
    contactID: string,
  ): Observable<
    ISpaceItemWithOptionalBriefAndOptionalDbo<IContactBrief, IContactDbo>
  > {
    return this.watchSpaceItemByIdWithSpaceRef(space, contactID).pipe(
      tap((contact) => console.log('contact loaded:', contactID, contact)),
    );
  }

  watchContactsByRole(
    space: ISpaceContext,
    filter?: IContactsFilter,
  ): Observable<IContactContext[]> {
    const f: IFilter[] = [
      // { field: 'spaceID', value: team.id, operator: '==' },
    ];
    if (filter?.status) {
      f.push({ field: 'status', value: filter.status, operator: '==' });
    }
    if (filter?.role) {
      f.push({
        field: 'roles',
        operator: 'array-contains',
        value: filter.role,
      });
    }
    return this.watchModuleSpaceItemsWithSpaceRef(space, { filter: f });
  }

  watchChildContacts(
    space: ISpaceContext,
    id: string,
    filter: IContactsFilter = { status: 'active' },
  ): Observable<IContactContext[]> {
    const f: IFilter[] = [
      { field: 'parentContactID', value: id, operator: '==' },
    ];
    if (filter.status) {
      f.push({ field: 'status', value: filter.status, operator: '==' });
    }
    if (filter.role) {
      f.push({
        field: 'roles',
        operator: 'array-contains',
        value: filter.role,
      });
    }
    return this.watchModuleSpaceItemsWithSpaceRef(space, { filter: f });
  }

  public changeContactRole(
    request: IChangeMemberRoleRequest,
  ): Observable<void> {
    return this.sneatApiService
      .post(`contactus/change_member_role`, request)
      .pipe(
        map(() => {
          return;
        }),
      );
  }

  public removeSpaceMember(
    request: IContactRequestWithOptionalMessage,
  ): Observable<ISpaceContext> {
    console.log(
      `removeSpaceMember(spaceID=${request.spaceID}, contactID=${request.contactID})`,
    );
    try {
      validateContactRequest(request);
    } catch (ex) {
      return throwError(() => ex);
    }

    // `contactus/remove_space_member` is the route the backend actually
    // registers (api4contactus/routes.go). This used to post to
    // `contactus/remove_team_member`, which is registered nowhere, so every
    // member removal from the browser 404'd -- including the "Leave team"
    // button. See issue #89.
    return this.sneatApiService.post('contactus/remove_space_member', request);
  }
}

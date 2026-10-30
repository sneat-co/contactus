import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { firstValueFrom } from 'rxjs';
import { InviteService } from './invite.service';

describe('InviteService', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      providers: [
        InviteService,
        {
          provide: SneatApiService,
          useValue: {
            post: vi.fn(),
            get: vi.fn(),
            delete: vi.fn(),
            postAsAnonymous: vi.fn(),
          },
        },
      ],
    }),
  );

  it('should be created', () => {
    expect(TestBed.inject(InviteService)).toBeTruthy();
  });

  describe('createInviteForMember', () => {
    it('maps the public member ID to the backend contact ID fields', async () => {
      const service = TestBed.inject(InviteService);
      const apiService = TestBed.inject(SneatApiService);
      const request = {
        spaceID: 'space1',
        to: { memberID: 'member1' },
        message: 'Welcome!',
      } as unknown;
      const mockResponse = { inviteID: 'invite1' };

      vi.spyOn(apiService, 'post').mockReturnValue(of(mockResponse));

      const result = await firstValueFrom(
        service.createInviteForMember(request),
      );
      expect(apiService.post).toHaveBeenCalledWith(
        'invites/create_invite_for_member',
        {
          spaceID: 'space1',
          contactID: 'member1',
          to: { contactID: 'member1' },
          message: 'Welcome!',
        },
      );
      expect(result).toEqual(mockResponse);
    });

    it('should exclude empty fields from request', async () => {
      const service = TestBed.inject(InviteService);
      const apiService = TestBed.inject(SneatApiService);
      const request = {
        spaceID: 'space1',
        to: { memberID: 'member1' },
        message: undefined,
      } as unknown;

      vi.spyOn(apiService, 'post').mockReturnValue(of({}));

      await firstValueFrom(service.createInviteForMember(request));
      const callArgs = (apiService.post as unknown).mock.calls[0][1];
      expect(callArgs.message).toBeUndefined();
      expect(callArgs.contactID).toBe('member1');
      expect(callArgs.to).toEqual({ contactID: 'member1' });
    });
  });

  describe('getInviteLinkForMember', () => {
    it('should call API with query parameters', async () => {
      const service = TestBed.inject(InviteService);
      const apiService = TestBed.inject(SneatApiService);
      const request = {
        spaceID: 'space1',
        to: { memberID: 'member1' },
      } as unknown;
      const mockResponse = { inviteLink: 'https://example.com/invite/123' };

      vi.spyOn(apiService, 'get').mockReturnValue(of(mockResponse));

      const result = await firstValueFrom(
        service.getInviteLinkForMember(request),
      );
      expect(apiService.get).toHaveBeenCalledWith(
        'invites/invite_link_for_member?space=space1&member=member1',
      );
      expect(result).toEqual(mockResponse);
    });
  });

  describe('getSpaceJoinInfo', () => {
    it('should call API and enrich response with invite details', async () => {
      const service = TestBed.inject(InviteService);
      const apiService = TestBed.inject(SneatApiService);
      const inviteID = 'invite1';
      const pin = '1234';
      const mockResponse = {
        space: { id: 'space1', title: 'Team Space' },
        invite: { to: { channel: 'email', address: 'test@example.com' } },
        member: { id: 'member1' },
      };

      vi.spyOn(apiService, 'postAsAnonymous').mockReturnValue(of(mockResponse));

      const result = await firstValueFrom(
        service.getSpaceJoinInfo(inviteID, pin),
      );
      expect(apiService.postAsAnonymous).toHaveBeenCalledWith(
        'space/join_info',
        { inviteID, pin },
      );
      expect(result.invite.id).toBe(inviteID);
      expect(result.invite.pin).toBe(pin);
    });
  });
});

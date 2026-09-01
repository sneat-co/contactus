import { TestBed } from '@angular/core/testing';
import { ErrorLogger } from '@sneat/core';
import { SneatUserService } from '@sneat/auth-core';
import { BehaviorSubject, of, Subject } from 'rxjs';
import { ContactusSpaceContextService } from './contactus-space-context.service';
import { ContactusSpaceService } from './contactus-space.service';
import { Firestore } from 'firebase/firestore';

vi.mock('firebase/firestore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('firebase/firestore')>();
  return {
    ...actual,
    collection: vi.fn().mockReturnValue({}),
  };
});

describe('ContactusSpaceContextService', () => {
  let destroyed$: Subject<void>;
  let userChanged: Subject<string | undefined>;
  let userService: {
    userState: ReturnType<typeof of>;
    userChanged: Subject<string | undefined>;
    currentUserID?: string;
  };
  let watchSpaceModuleRecord: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    destroyed$ = new Subject<void>();
    userChanged = new Subject<string | undefined>();
    userService = {
      userState: of({}),
      userChanged,
      currentUserID: undefined,
    };
    watchSpaceModuleRecord = vi.fn(() => of({}));
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: () => vi.fn(),
          },
        },
        {
          provide: SneatUserService,
          useValue: userService,
        },
        {
          provide: ContactusSpaceService,
          useValue: {
            watchSpaceModuleRecord,
            watchContactBriefs: vi.fn(() => of([])),
          },
        },
        {
          provide: Firestore,
          useValue: { type: 'Firestore', toJSON: () => ({}) },
        },
      ],
    });
  });

  afterEach(() => {
    destroyed$.next();
    destroyed$.complete();
  });

  it('should be created', () => {
    const service = TestBed.runInInjectionContext(
      () =>
        new ContactusSpaceContextService(
          destroyed$.asObservable(),
          of(undefined),
          of(undefined),
        ),
    );
    expect(service).toBeTruthy();
  });

  it('waits for the root space record before reading the nested contactus record', () => {
    const spaceID$ = new Subject<string | undefined>();
    const spaceDbo$ = new Subject<object | undefined | null>();
    TestBed.runInInjectionContext(
      () =>
        new (ContactusSpaceContextService as unknown as new (
          destroyed: Subject<void>,
          spaceID: Subject<string | undefined>,
          spaceDbo: Subject<object | undefined | null>,
        ) => ContactusSpaceContextService)(destroyed$, spaceID$, spaceDbo$),
    );

    spaceID$.next('family-space');
    userService.currentUserID = 'test-user';
    userChanged.next('test-user');
    expect(watchSpaceModuleRecord).not.toHaveBeenCalled();

    spaceDbo$.next({ type: 'family', userIDs: ['test-user'] });
    expect(watchSpaceModuleRecord).toHaveBeenCalledTimes(1);
    expect(watchSpaceModuleRecord).toHaveBeenLastCalledWith('family-space');

    spaceID$.next('another-space');
    spaceDbo$.next(undefined);
    expect(watchSpaceModuleRecord).toHaveBeenCalledTimes(1);
    spaceDbo$.next({ type: 'family', userIDs: ['test-user'] });
    expect(watchSpaceModuleRecord).toHaveBeenCalledTimes(2);
    expect(watchSpaceModuleRecord).toHaveBeenLastCalledWith('another-space');
  });

  it('keeps the nested record watcher alive when the space ID stream replays its current value', () => {
    const spaceID$ = new BehaviorSubject<string | undefined>('family-space');
    const spaceDbo$ = new BehaviorSubject<object | undefined | null>({
      type: 'family',
      userIDs: ['test-user'],
    });
    const contactusRecord$ = new Subject<{
      id: string;
      dbo: { contacts: Record<string, object> };
    }>();
    watchSpaceModuleRecord.mockImplementation(() => contactusRecord$);
    userService.currentUserID = 'test-user';

    const service = TestBed.runInInjectionContext(
      () =>
        new (ContactusSpaceContextService as unknown as new (
          destroyed: Subject<void>,
          spaceID: BehaviorSubject<string | undefined>,
          spaceDbo: BehaviorSubject<object | undefined | null>,
        ) => ContactusSpaceContextService)(destroyed$, spaceID$, spaceDbo$),
    );
    const received: unknown[] = [];
    service.contactusSpaceContext$.subscribe((record) => received.push(record));

    const record = {
      id: 'family-space',
      dbo: {
        contacts: {
          self: {
            type: 'person',
            userID: 'test-user',
            roles: ['member'],
          },
        },
      },
    };
    contactusRecord$.next(record);

    expect(watchSpaceModuleRecord).toHaveBeenCalledWith('family-space');
    expect(received).toEqual([record]);
  });
});

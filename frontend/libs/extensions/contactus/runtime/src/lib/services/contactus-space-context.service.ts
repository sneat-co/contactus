import { inject } from '@angular/core';
import { SneatUserService } from '@sneat/auth-core';
import { IContactusSpaceDboAndID } from '@sneat/extension-contactus-contract';
import { ContactusSpaceService } from './contactus-space.service';
import { ErrorLogger } from '@sneat/core';
import { ISpaceDbo } from '@sneat/dto';
import { Observable, Subject, Subscription, takeUntil } from 'rxjs';

// TODO: ContactusSpaceContextService can be abstracted and reused by other entities
export class ContactusSpaceContextService {
  // Is used to emit contactus space record changes
  private readonly contactusSpaceContext = new Subject<
    IContactusSpaceDboAndID | undefined
  >();

  public readonly contactusSpaceContext$ =
    this.contactusSpaceContext.asObservable();

  private spaceID?: string;
  private spaceDbo?: ISpaceDbo | null;
  private currentUserID?: string;
  private currentSubscribedSpaceID?: string;
  private spaceModuleRecordSub?: Subscription;

  private readonly errorLogger = inject(ErrorLogger);
  private readonly userService = inject(SneatUserService);
  private readonly contactusSpaceService = inject(ContactusSpaceService);

  constructor(
    private readonly destroyed$: Observable<void>,
    private readonly spaceID$: Observable<string | undefined>,
    private readonly spaceDbo$: Observable<ISpaceDbo | undefined | null>,
  ) {
    this.currentUserID = this.userService.currentUserID;

    destroyed$.subscribe({
      next: () => {
        this.contactusSpaceContext.complete();
      },
    });
    spaceID$.pipe(takeUntil(destroyed$)).subscribe({
      next: (spaceID) => {
        if (this.spaceID === spaceID && this.spaceDbo) {
          return;
        }
        this.spaceID = spaceID;
        this.spaceDbo = undefined;
        this.checkAndSubscribe();
      },
    });
    spaceDbo$.pipe(takeUntil(destroyed$)).subscribe({
      next: (spaceDbo) => {
        this.spaceDbo = spaceDbo;
        this.checkAndSubscribe();
      },
    });
    this.userService.userChanged.pipe(takeUntil(destroyed$)).subscribe({
      next: (uid) => {
        this.currentUserID = uid;
        this.checkAndSubscribe();
      },
    });
  }

  private checkAndSubscribe(): void {
    const shouldSubscribe = !!(
      this.spaceID &&
      this.spaceDbo &&
      (this.currentUserID || this.userService.currentUserID)
    );
    if (shouldSubscribe) {
      if (this.currentSubscribedSpaceID !== this.spaceID) {
        this.subscribeForContactusSpaceChanges(this.spaceID);
      }
    } else {
      this.currentSubscribedSpaceID = undefined;
      this.spaceModuleRecordSub?.unsubscribe();
      this.spaceModuleRecordSub = undefined;
      this.contactusSpaceContext.next(undefined);
    }
  }

  private readonly subscribeForContactusSpaceChanges = (
    spaceID?: string,
  ): void => {
    this.spaceModuleRecordSub?.unsubscribe();
    if (!spaceID) {
      this.currentSubscribedSpaceID = undefined;
      return;
    }
    this.currentSubscribedSpaceID = spaceID;
    this.spaceModuleRecordSub = this.contactusSpaceService
      .watchSpaceModuleRecord(spaceID)
      .pipe(takeUntil(this.destroyed$))
      .subscribe({
        next: this.onContactusSpaceChanged,
        error: this.errorLogger.logErrorHandler(
          'ContactusSpaceContextService: failed to get contactus space record',
        ),
      });
  };

  private readonly onContactusSpaceChanged = (
    contactusSpace: IContactusSpaceDboAndID,
  ): void => {
    console.log(
      'ContactusSpaceContextService.onContactusSpaceChanged()',
      contactusSpace,
    );
    this.contactusSpaceContext.next(contactusSpace);
  };
}

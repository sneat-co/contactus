import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnChanges,
  signal,
  SimpleChanges,
  ViewChild,
} from '@angular/core';
import {
  FormsModule,
  ReactiveFormsModule,
  UntypedFormGroup,
} from '@angular/forms';
import {
  IonButton,
  IonCard,
  IonCardContent,
  IonCardHeader,
  IonCardSubtitle,
  IonCardTitle,
  IonCol,
  IonGrid,
  IonLabel,
  IonRow,
  IonSpinner,
  NavController,
} from '@ionic/angular';
import { namesToUrlParams } from '@sneat/auth-models';
import { MemberService } from '../../../services';
import { PersonWizardComponent } from '@sneat/extension-contactus-ui';
import { formNexInAnimation } from '@sneat/core';
import { personNames } from '@sneat/auth-ui';
import { RoutingState } from '@sneat/core';
import {
  IContactusSpaceDboAndID,
  ICreateSpaceMemberRequest,
  IPersonRequirements,
  isRelatedPersonReady,
  MemberContactType,
  NewContactBaseDboAndSpaceRef,
} from '@sneat/extension-contactus-contract';
import { zipMapBriefsWithIDs } from '@sneat/space-models';
import { WithNewContactInput } from '@sneat/extension-contactus-ui';
import { ClassName } from '@sneat/ui';
import { toSvg } from 'better-qr';

@Component({
  animations: [formNexInAnimation],
  imports: [
    FormsModule,
    ReactiveFormsModule,
    PersonWizardComponent,
    IonCard,
    IonCardContent,
    IonCardHeader,
    IonCardTitle,
    IonCardSubtitle,
    IonButton,
    IonSpinner,
    IonLabel,
    IonRow,
    IonGrid,
    IonCol,
  ],
  providers: [{ provide: ClassName, useValue: 'NewMemberFormComponent' }],
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'sneat-new-member-form',
  templateUrl: 'new-member-form.component.html',
})
export class NewMemberFormComponent
  extends WithNewContactInput
  implements OnChanges
{
  // A signal, so $isContactReady and $canSubmit follow requirement changes
  // under zoneless change detection.
  private readonly $personRequirements = signal<IPersonRequirements>({
    ageGroup: { required: true },
    gender: { required: true },
  });
  public get personRequirements(): IPersonRequirements {
    return this.$personRequirements();
  }
  public set personRequirements(value: IPersonRequirements) {
    this.$personRequirements.set(value);
  }

  private readonly navController = inject(NavController);

  private readonly hasNavHistory: boolean;
  protected readonly $isSubmitting = signal(false);

  protected readonly $canSubmit = computed(
    () =>
      this.$spaceRef().id &&
      !this.$isSubmitting() &&
      this.$isContactReady() &&
      !this.addMemberForm.disabled && //TODO(check) Could be a problem with Push detection strategy?
      this.addMemberForm.valid,
  );

  protected readonly $selfAddUrl = computed(() => {
    const contact = this.$contact();
    let url = `https://sneat.app/pwa/join?family=${contact.space.id}`;
    const { gender, ageGroup } = contact.dbo;
    if (
      gender &&
      gender !== 'unknown' &&
      gender !== 'undisclosed' &&
      gender !== 'other'
    ) {
      url += '&gender=' + gender;
    }
    if (ageGroup) {
      url += '&ageGroup=' + ageGroup;
    }
    url += namesToUrlParams(contact.dbo.names);
    url +=
      '&utm_source=sneat.app&utm_medium=share_link&utm_campaign=new_member';
    return url;
  });

  protected readonly $selfAddQrSrc = computed(
    () =>
      `data:image/svg+xml;charset=utf-8,${encodeURIComponent(
        toSvg(this.$selfAddUrl(), {
          errorCorrectionLevel: 'M',
          margin: 2,
          moduleSize: 4,
        }),
      )}`,
  );

  protected contactusSpace?: IContactusSpaceDboAndID;

  protected readonly $isContactReady = computed(() => {
    const contact = this.$contact();
    return (
      contact && isRelatedPersonReady(contact.dbo, this.personRequirements)
    );
  });

  @ViewChild(PersonWizardComponent, { static: false })
  personFormComponent?: PersonWizardComponent;
  // @ViewChild('emailInput', { static: false }) emailInput?: IonInput;
  // @ViewChild('genderFirstInput', { static: false }) genderFirstInput?: IonRadio;

  // public get isPersonFormReady(): boolean {
  // 	return isRelatedPersonNotReady(this.member, this.personRequirements);
  // }
  //
  // public readonly setFocusToInput = createSetFocusToInput(
  // 	this.params.errorLogger,
  // );

  // public readonly memberType = new FormControl<TeamMemberType>('member', [
  // 	Validators.required,
  // ]);

  public addMemberForm = new UntypedFormGroup({
    // email: this.email,
    // phone: this.phone,
    // ageGroup: this.ageGroup,
    // relationship: this.relationship,
  });

  private readonly memberService = inject(MemberService);

  public constructor() {
    super();
    const routingState = inject(RoutingState);
    this.hasNavHistory = routingState.hasHistory();
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['$space']) {
      this.setPersonRequirements(this.$contact());
    }
  }

  private setPersonRequirements(contact: NewContactBaseDboAndSpaceRef): void {
    const spaceRef = this.$spaceRef();
    this.personRequirements = {
      // TODO: Should we move it inside person form wizard?
      ...this.personRequirements,
      ageGroup:
        spaceRef.type === 'family' && contact.dbo.type !== 'animal'
          ? { required: true }
          : { hide: true },
      roles:
        spaceRef.type === 'family' && contact.dbo.type !== 'animal'
          ? { hide: true }
          : { required: true },
      relatedAs:
        spaceRef.type === 'family' && contact.dbo.type !== 'animal'
          ? { required: true }
          : { hide: true },
    };
  }

  submit(): void {
    // if (!this.hasNames) {
    // 	alert('Please enter first or last or full name of the new member');
    // 	if (!this.firstName.value && !this.lastName.value) {
    // 		this.setFocusToInput(this.firstNameInput);
    // 	} else {
    // 		this.setFocusToInput(this.fullNameInput);
    // 	}
    // 	return;
    // }
    if (!this.personFormComponent) {
      throw '!this.personFormComponent';
    }
    const spaceRef = this.$spaceRef();
    const contact = this.$contact();
    if (!spaceRef?.id) {
      this.errorLogger.logError(
        'not able to add new member without space context',
      );
      return;
    }
    if (!contact) {
      this.errorLogger.logError('member field is undefined');
      return;
    }
    if (this.personRequirements.ageGroup?.required && !contact.dbo.ageGroup) {
      throw new Error('Age group is a required field');
    }
    if (this.personRequirements.gender?.required && !contact.dbo.gender) {
      throw new Error('Gender is a required field');
    }
    const displayName = personNames(contact.dbo.names);
    const duplicateMember = zipMapBriefsWithIDs(
      this.contactusSpace?.dbo?.contacts,
    )?.find((m) => personNames(m.brief.names) === displayName);
    if (duplicateMember) {
      alert('There is already a member with same name: ' + displayName);
      return;
    }

    const request: ICreateSpaceMemberRequest = {
      ...contact.dbo,
      // The API requires an age group; a company or team member is not asked
      // for one (the step is hidden), so it is sent as unknown.
      ageGroup:
        contact.dbo.ageGroup ||
        (this.personRequirements.ageGroup?.hide ? 'unknown' : undefined),
      type: contact.dbo.type as MemberContactType,
      status: 'active',
      countryID: '--',
      roles: ['contributor'],
      spaceID: spaceRef.id,
    };

    this.$isSubmitting.set(true);
    this.addMemberForm.disable();
    this.memberService.createMember(request).subscribe({
      // eslint-disable-next-line @typescript-eslint/no-unused-vars
      next: (_member) => {
        // console.log('member created:', member);
        if (this.hasNavHistory) {
          this.navController
            .pop()
            .catch(
              this.errorLogger.logErrorHandler(
                'failed to navigate to prev page',
              ),
            );
        } else {
          this.spaceNavService
            .navigateBackToSpacePage(spaceRef, 'members')
            .catch(
              this.errorLogger.logErrorHandler(
                'failed to navigate back to members page',
              ),
            );
        }
      },
      error: (err) => {
        this.errorLogger.logError(err, 'Failed to create a new member');
        this.addMemberForm.enable();
        setTimeout(() => {
          this.$isSubmitting.set(false);
        }, 1000);
      },
    });

    // this.startCommuneReadwriteTx([MemberKind], (tx, communeDto, userDto) =>
    // 	this.membersService.addCommuneItem(
    // 		{
    // 			...memberDto,
    // 			communeId: communeDto.id,
    // 		},
    // 		tx,
    // 	))
    // 	.subscribe({
    // 			next: member => {
    // 				console.log('New member ID:', member.id);
    // 				setTimeout(
    // 					() => {
    // 						this.navigateRoot(
    // 							'member',
    // 							{ id: member.id },
    // 							{ memberDto: member },
    // 						);
    // 					},
    // 					// tslint:disable-next-line:no-magic-numbers
    // 					100,
    // 				);
    // 			},
    // 			error: err => {
    // 				this.errorLogger.logError(err, 'Failed to create new member');
    // 			},
    // 		},
    // 	);
  }

  onContactChanged(contact: NewContactBaseDboAndSpaceRef): void {
    // console.log('NewMemberFormComponent.onContactChanged()', contact);
    this.setPersonRequirements(contact);
    this.contactChange.emit(contact);
  }
}

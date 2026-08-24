import {
  Component,
  EventEmitter,
  Input,
  OnChanges,
  Output,
  SimpleChanges,
  ChangeDetectionStrategy,
  input,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  IonCard,
  IonCol,
  IonGrid,
  IonIcon,
  IonInput,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonRow,
  IonSelect,
  IonSelectOption,
} from '@ionic/angular';
import { IPhone } from '@sneat/extension-contactus-contract';

type PhoneType = 'personal' | 'mobile' | 'work' | 'fax' | 'landline';

const phoneTypes: { id: PhoneType; title: string }[] = [
  { id: 'personal', title: 'Personal' },
  { id: 'mobile', title: 'Mobile' },
  { id: 'landline', title: 'Landline' },
  { id: 'work', title: 'Work' },
  { id: 'fax', title: 'Fax' },
];

const emptyPhones: IPhone[] = [
  { type: 'personal', number: '' },
  { type: 'work', number: '' },
];

@Component({
  selector: 'sneat-phones-form',
  templateUrl: './phones-form.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonIcon,
    IonGrid,
    IonRow,
    IonCol,
    IonItem,
    IonSelect,
    IonSelectOption,
    IonInput,
  ],
})
export class PhonesFormComponent implements OnChanges {
  readonly disabled = input(false);

  readonly hideHeader = input(false);
  readonly isActiveInWizard = input(false);

  readonly types = phoneTypes;

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() phones?: IPhone[] = emptyPhones;
  @Output() readonly phonesChange = new EventEmitter<IPhone[]>();

  ngOnChanges(changes: SimpleChanges): void {
    const phonesChange = changes['phones'];
    if (phonesChange && !phonesChange.currentValue) {
      this.phones = emptyPhones;
    }
  }

  typeChanged(event: Event, i: number): void {
    event.stopPropagation();
    if (this.phones) {
      this.phones[i] = {
        ...this.phones[i],
        type: (event as CustomEvent).detail.value,
      };
    }
  }

  numberChanged(event: Event, i: number): void {
    event.stopPropagation();
    if (this.phones) {
      this.phones[i] = {
        ...this.phones[i],
        number: (event as CustomEvent).detail.value,
      };
    }
  }
}

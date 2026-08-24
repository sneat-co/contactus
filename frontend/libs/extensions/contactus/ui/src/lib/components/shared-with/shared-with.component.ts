import { Component, ChangeDetectionStrategy, input } from '@angular/core';
import {
  IonCard,
  IonCardHeader,
  IonCardTitle,
  IonCheckbox,
  IonIcon,
  IonItem,
  IonLabel,
  IonSelect,
  IonSelectOption,
  IonToggle,
} from '@ionic/angular';

@Component({
  selector: 'sneat-shared-with',
  templateUrl: './shared-with.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonCard,
    IonCardHeader,
    IonItem,
    IonLabel,
    IonSelect,
    IonSelectOption,
    IonCardTitle,
    IonCheckbox,
    IonToggle,
    IonIcon,
  ],
})
export class SharedWithComponent {
  readonly title = input<string>();
}

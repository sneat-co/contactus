import {
  Component,
  EventEmitter,
  Input,
  Output,
  ChangeDetectionStrategy,
  input,
} from '@angular/core';
import {
  IonButton,
  IonButtons,
  IonIcon,
  IonLabel,
  IonSpinner,
} from '@ionic/angular';

export interface Option {
  readonly id: string;
  readonly title?: string;
}

export interface OptionEvent {
  readonly uiEvent: Event;
  readonly option: Option;
}

@Component({
  selector: 'sneat-inlist-options',
  templateUrl: './inlist-options.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButtons, IonButton, IonSpinner, IonLabel, IonIcon],
})
export class InlistOptionsComponent {
  public readonly options = input<readonly Option[]>();
  @Output() public readonly optionSelected = new EventEmitter<OptionEvent>();

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() public selectedOption?: Option;

  protected onOptionSelected($event: Event, selected: Option): void {
    $event.stopPropagation();
    $event.preventDefault();
    this.selectedOption = selected;
    this.optionSelected.emit({ uiEvent: $event, option: selected });
  }
}

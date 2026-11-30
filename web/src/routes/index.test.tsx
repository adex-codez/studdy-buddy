import { fireEvent, render } from '@solidjs/testing-library';
import { flush } from 'solid-js';
import { describe, expect, test } from 'vitest';

import Home from './index';

describe('<Home />', () => {
  test('renders the stack and increments the counter', () => {
    const { getByRole, getByText } = render(() => <Home />);

    expect(getByText('Solid 2')).toBeInTheDocument();

    const button = getByRole('button');
    expect(button).toHaveTextContent('Clicks: 0');

    fireEvent.click(button);
    flush();

    expect(button).toHaveTextContent('Clicks: 1');
  });
});
